package tela

// Este arquivo transforma os elementos da página em HTML.
// Você não precisa mexer aqui, mas é bom ler depois pra entender como funciona por dentro.

import (
	"net/http"
	"strings"

	"github.com/RichardLhamas99/vitrine/banco"
)

// ---------- Raio-X do banco (SQL e diagrama) ----------

// Codigo mostra um bloco de código (com fonte de programador).
func (p *Pagina) Codigo(texto string) {
	p.addHTML(`<pre class="codigo"><code>` + esc(texto) + `</code></pre>`)
}

// CodigoSQLDoBanco mostra o código SQL que cria todas as tabelas do banco.
func (p *Pagina) CodigoSQLDoBanco(db *banco.Banco) {
	codigo, err := db.CodigoSQL()
	if err != nil {
		p.Erro(err)
		return
	}
	p.Codigo(codigo)
}

// DiagramaDoBanco desenha as tabelas do banco e as ligações entre elas.
// O desenho é feito em SVG pelo próprio Go: funciona sem internet.
func (p *Pagina) DiagramaDoBanco(db *banco.Banco) {
	svg, err := db.Diagrama()
	if err != nil {
		p.Erro(err)
		return
	}
	p.addHTML(`<div class="diagrama">` + svg + `</div>`)
}

// HistoricoSQL mostra os últimos comandos SQL que a biblioteca rodou por você.
func (p *Pagina) HistoricoSQL(db *banco.Banco, quantos int) {
	comandos := db.UltimosComandos(quantos)
	if len(comandos) == 0 {
		p.Info("Nenhum comando SQL rodou ainda.")
		return
	}
	var b strings.Builder
	b.WriteString(`<div class="historico">`)
	for _, c := range comandos {
		classe := ""
		extra := ""
		if c.Erro != "" {
			classe = " com-erro"
			extra = `<small class="erro-sql">Erro: ` + esc(c.Erro) + `</small>`
		}
		b.WriteString(`<div class="linha-sql` + classe + `"><small>` + c.Quando.Format("15:04:05") + `</small><code>` +
			esc(c.Texto()) + `</code>` + extra + `</div>`)
	}
	b.WriteString(`</div>`)
	p.addHTML(b.String())
}

// PaginaDoBanco cria pronta uma página "/banco" com o diagrama, o código SQL das
// tabelas e o histórico de comandos. Se o login estiver ativo, só quem entrou vê.
func (a *App) PaginaDoBanco(db *banco.Banco) {
	a.registrarComRegra("/banco", "Banco de dados", regraSeLogin, func(p *Pagina) {
		p.Titulo("Banco de dados")
		p.Texto("O que o sistema guarda e como guarda.")

		p.Subtitulo("Diagrama das tabelas")
		p.Texto("Cada caixa é uma tabela. As linhas azuis ligam uma coluna à tabela que ela aponta: um registro da esquerda pode ter vários da direita.")
		p.DiagramaDoBanco(db)

		p.Subtitulo("Código SQL que cria as tabelas")
		p.CodigoSQLDoBanco(db)

		p.Subtitulo("Últimos comandos SQL")
		p.Texto("Cada Inserir, Listar, Excluir... vira um desses comandos. Os mais novos ficam em cima.")
		p.HistoricoSQL(db, 30)
	})
}

// ---------- Montagem da página inteira ----------

func (a *App) desenhar(w http.ResponseWriter, r *http.Request, p *Pagina, titulo string, anteriores []mensagem) {
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="pt-BR"><head><meta charset="utf-8">`)
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">`)
	b.WriteString(`<title>` + esc(titulo) + ` | ` + esc(a.nome) + `</title>`)
	b.WriteString(`<style>` + estilo + `</style></head><body><div class="moldura">`)

	// Menu lateral
	b.WriteString(`<aside class="lateral"><a class="marca" href="/">` + esc(a.nome) + `</a><nav>`)
	for _, item := range a.menu {
		if a.ehProtegida(item.regra) && p.usuario == nil {
			continue
		}
		atual := ""
		if item.caminho == r.URL.Path {
			atual = ` aria-current="page"`
		}
		b.WriteString(`<a href="` + esc(item.caminho) + `"` + atual + `>` + esc(item.titulo) + `</a>`)
	}
	b.WriteString(`</nav>`)
	if a.login {
		b.WriteString(`<div class="conta">`)
		if p.usuario != nil {
			b.WriteString(`<span>` + esc(p.usuario.Nome) + `</span><a href="/sair">Sair</a>`)
		} else {
			b.WriteString(`<a href="/entrar">Entrar</a>`)
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</aside><main>`)

	for _, m := range anteriores {
		b.WriteString(htmlMensagem(m.Tipo, m.Texto))
	}

	b.WriteString(`<form method="post" autocomplete="off">`)
	for i := 0; i < len(p.elementos); i++ {
		el := p.elementos[i]
		switch el.tipo {
		case "html":
			b.WriteString(el.html)
		case "campo":
			b.WriteString(htmlCampo(el.campo))
		case "metrica":
			// várias métricas seguidas ficam lado a lado
			b.WriteString(`<div class="numeros">`)
			for ; i < len(p.elementos) && p.elementos[i].tipo == "metrica"; i++ {
				m := p.elementos[i]
				b.WriteString(`<div class="numero"><span>` + esc(m.rotulo) + `</span><strong>` + esc(m.valor) + `</strong></div>`)
			}
			i--
			b.WriteString(`</div>`)
		}
	}
	b.WriteString(`</form></main></div></body></html>`)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(b.String()))
}

func htmlCampo(c *campo) string {
	nome := esc(c.nome)
	rotulo := esc(c.rotulo)
	valor := esc(c.valor)
	switch c.tipo {
	case "textarea":
		return `<label>` + rotulo + `<textarea name="` + nome + `" rows="3">` + valor + `</textarea></label>`
	case "select":
		var b strings.Builder
		b.WriteString(`<label>` + rotulo + `<select name="` + nome + `">`)
		for _, o := range c.opcoes {
			sel := ""
			if o == c.valor {
				sel = " selected"
			}
			b.WriteString(`<option value="` + esc(o) + `"` + sel + `>` + esc(o) + `</option>`)
		}
		b.WriteString(`</select></label>`)
		return b.String()
	case "checkbox":
		marcado := ""
		if c.valor == "sim" {
			marcado = " checked"
		}
		return `<label class="marcar"><input type="checkbox" name="` + nome + `" value="sim"` + marcado + `> ` + rotulo + `</label>`
	case "password":
		return `<label>` + rotulo + `<input type="password" name="` + nome + `" autocomplete="new-password"></label>`
	case "decimal":
		return `<label>` + rotulo + `<input type="text" inputmode="decimal" name="` + nome + `" value="` + valor + `"></label>`
	default: // text, email, number
		return `<label>` + rotulo + `<input type="` + c.tipo + `" name="` + nome + `" value="` + valor + `"></label>`
	}
}

func htmlMensagem(tipo, texto string) string {
	return `<div class="msg msg-` + tipo + `" role="alert">` + esc(texto) + `</div>`
}

// Visual: "ficha de estoque preenchida à caneta azul".
// Só fontes do sistema, para funcionar sem internet.
const estilo = `
:root {
  --papel: #ECEFEA; --folha: #F8F9F6; --tinta: #1F2A2B; --apagado: #6A7470;
  --linha: #C9D0C7; --caneta: #2340A0; --caneta-forte: #182E7A;
  --conferido: #2F6B40; --carimbo: #A8322A; --atencao: #8A6100;
  --placa: Bahnschrift, "DIN Alternate", "DIN Condensed", "Roboto Condensed", "Arial Narrow", sans-serif;
  --corpo: "Segoe UI", system-ui, -apple-system, Roboto, "Helvetica Neue", sans-serif;
  --codigo: "Cascadia Mono", Consolas, Menlo, "DejaVu Sans Mono", monospace;
}
* { box-sizing: border-box; }
body { margin: 0; background: var(--papel); color: var(--tinta); font: 16px/1.55 var(--corpo); }
.moldura { display: grid; grid-template-columns: 220px 1fr; min-height: 100vh; }

.lateral { background: var(--tinta); color: #DDE3DC; padding: 1.5rem 0; display: flex; flex-direction: column; position: sticky; top: 0; height: 100vh; }
.marca { font: 600 1.45rem/1.1 var(--placa); color: #fff; text-decoration: none; padding: 0 1.5rem 1.5rem; letter-spacing: .01em; }
.lateral nav { display: flex; flex-direction: column; }
.lateral nav a { color: #C3CCC2; text-decoration: none; padding: .55rem 1.5rem; border-left: 4px solid transparent; }
.lateral nav a:hover { color: #fff; background: rgba(255,255,255,.05); }
.lateral nav a[aria-current] { color: #fff; border-left-color: #7D97F0; background: rgba(255,255,255,.07); }
.conta { margin-top: auto; padding: 1rem 1.5rem 0; border-top: 1px solid rgba(255,255,255,.12); display: flex; justify-content: space-between; font-size: .92rem; }
.conta a { color: #fff; }

main { padding: 2.5rem 3rem 4rem; max-width: 1080px; width: 100%; }
h2 { font: 600 2.1rem/1.15 var(--placa); margin: 0 0 1.5rem; }
h4 { font: 600 1.2rem/1.3 var(--placa); margin: 2.5rem 0 .4rem; }
p { margin: 0 0 1rem; max-width: 68ch; }
a { color: var(--caneta); }
hr { border: 0; border-top: 1px solid var(--linha); margin: 2rem 0; }

label { display: block; max-width: 34rem; margin-bottom: 1.25rem; font-size: .9rem; color: var(--apagado); }
input, select, textarea { display: block; width: 100%; margin-top: .2rem; padding: .45rem .1rem; font: 1.05rem var(--corpo); color: var(--caneta);
  background: transparent; border: 0; border-bottom: 2px solid var(--tinta); border-radius: 0; }
select { padding-left: 0; }
textarea { border: 2px solid var(--tinta); padding: .5rem; }
input:focus, select:focus, textarea:focus { outline: none; border-color: var(--caneta); background: rgba(35,64,160,.05); }
label.marcar { display: flex; align-items: center; gap: .5rem; color: var(--tinta); }
label.marcar input { width: 1.1rem; height: 1.1rem; margin: 0; accent-color: var(--caneta); }

button { font: 600 1rem var(--corpo); padding: .6rem 1.4rem; border: 0; border-radius: 3px; background: var(--caneta); color: #fff; cursor: pointer; margin: .25rem .6rem 1.5rem 0; }
button:hover { background: var(--caneta-forte); }
:focus-visible { outline: 3px solid #7D97F0; outline-offset: 2px; }
button.pequeno { background: none; color: var(--carimbo); padding: .2rem .3rem; margin: 0; font-weight: 500; text-decoration: underline; text-underline-offset: 3px; }
button.pequeno:hover { background: none; color: #7E1F19; }

.numeros { display: flex; flex-wrap: wrap; border-top: 2px solid var(--tinta); border-bottom: 1px solid var(--linha); margin-bottom: 2rem; }
.numero { flex: 1 1 160px; padding: .8rem 1.25rem .9rem 0; margin-right: 1.25rem; border-right: 1px solid var(--linha); }
.numero:last-child { border-right: 0; margin-right: 0; }
.numero span { display: block; font-size: .88rem; color: var(--apagado); }
.numero strong { font: 600 2.2rem/1.1 var(--placa); font-variant-numeric: tabular-nums; }

.overflow-auto { overflow-x: auto; margin: .5rem 0 1.5rem; background: var(--folha); border: 1px solid var(--linha); }
table { width: 100%; border-collapse: collapse; font-size: .95rem; font-variant-numeric: tabular-nums; }
th { text-align: left; font-weight: 600; padding: .65rem .9rem; border-bottom: 2px solid var(--tinta); white-space: nowrap; }
td { padding: .55rem .9rem; border-bottom: 1px solid #DDE2DA; }
tbody tr:hover { background: #EEF1FA; }
td.acao { text-align: right; width: 1%; white-space: nowrap; }
.vazio { color: var(--apagado); padding: 1rem 0; }

.msg { padding: .7rem 1rem; margin-bottom: 1.25rem; border-left: 4px solid; background: var(--folha); max-width: 52rem; }
.msg-sucesso { border-color: var(--conferido); color: #234F30; }
.msg-erro    { border-color: var(--carimbo);   color: #7E1F19; }
.msg-aviso   { border-color: #C69200;          color: var(--atencao); }
.msg-info    { border-color: var(--caneta);    color: var(--caneta-forte); }

pre.codigo { background: var(--tinta); color: #E3E8E1; padding: 1.1rem 1.3rem; font: .85rem/1.6 var(--codigo); white-space: pre-wrap; overflow-x: auto; border-radius: 3px; }
code { font-family: var(--codigo); }
.diagrama { background: var(--folha); border: 1px solid var(--linha); padding: 1rem; margin-bottom: 1rem; overflow-x: auto; }
.diagrama svg { display: block; max-width: none; }
.historico { font-size: .85rem; }
.linha-sql { display: grid; grid-template-columns: 4.5rem 1fr; column-gap: .9rem; align-items: baseline; padding: .45rem 0; border-bottom: 1px solid var(--linha); }
.linha-sql small { color: var(--apagado); font-variant-numeric: tabular-nums; }
.linha-sql.com-erro code { color: var(--carimbo); }
.erro-sql { color: var(--carimbo); grid-column: 2; }

@media (max-width: 760px) {
  .moldura { grid-template-columns: 1fr; }
  .lateral { position: static; height: auto; padding: 1rem 0 0; }
  .lateral nav { flex-direction: row; flex-wrap: wrap; }
  .lateral nav a { border-left: 0; border-bottom: 3px solid transparent; padding: .5rem 1rem; }
  .lateral nav a[aria-current] { border-bottom-color: #7D97F0; }
  .conta { margin-top: 0; padding: .6rem 1rem; }
  main { padding: 1.5rem 1.1rem 3rem; }
}
`
