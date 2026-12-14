package tela

import (
	"fmt"
	"html"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/RichardLhamas99/vitrine/banco"
)

// Pagina é a "folha em branco" onde você monta a tela.
// Cada função (Titulo, Campo, Botao...) adiciona um pedaço, de cima pra baixo.
//
// A sua função de página roda DE NOVO a cada clique.
// Por isso Campo devolve o que a pessoa digitou e Botao devolve true quando foi clicado.
type Pagina struct {
	w         http.ResponseWriter
	r         *http.Request
	app       *App
	usuario   *Usuario
	elementos []elemento
	enviado   bool           // true quando a pessoa clicou em algum botão
	nomes     map[string]int // para não repetir nomes de campos
	mensagens []mensagem     // mensagens que sobrevivem ao Recarregar
}

type elemento struct {
	tipo   string // "html", "campo", "metrica"
	html   string
	campo  *campo
	rotulo string
	valor  string
}

type campo struct {
	tipo   string // text, password, number, textarea, select, checkbox
	rotulo string
	nome   string
	valor  string
	opcoes []string
}

type mensagem struct {
	Tipo  string `json:"t"`
	Texto string `json:"x"`
}

// sinais usados para interromper a página e começar de novo
type sinalRecarregar struct{}
type sinalRedirecionar struct{ url string }

// ---------- Textos ----------

// Titulo escreve um título grande.
func (p *Pagina) Titulo(texto string) { p.addHTML("<h2>" + esc(texto) + "</h2>") }

// Subtitulo escreve um título menor.
func (p *Pagina) Subtitulo(texto string) { p.addHTML("<h4>" + esc(texto) + "</h4>") }

// Texto escreve um parágrafo. Aceita qualquer coisa: texto, número...
func (p *Pagina) Texto(valores ...any) {
	p.addHTML("<p>" + esc(fmt.Sprint(valores...)) + "</p>")
}

// Link coloca um link para outra página.
func (p *Pagina) Link(texto, endereco string) {
	p.addHTML(`<p><a href="` + esc(endereco) + `">` + esc(texto) + `</a></p>`)
}

// Separador desenha uma linha para separar partes da tela.
func (p *Pagina) Separador() { p.addHTML("<hr>") }

// ---------- Mensagens coloridas ----------

// Sucesso mostra uma mensagem verde.
func (p *Pagina) Sucesso(texto string) { p.mensagem("sucesso", texto) }

// Erro mostra uma mensagem vermelha. Aceita texto ou um erro do Go.
func (p *Pagina) Erro(erro any) { p.mensagem("erro", fmt.Sprint(erro)) }

// Aviso mostra uma mensagem amarela.
func (p *Pagina) Aviso(texto string) { p.mensagem("aviso", texto) }

// Info mostra uma mensagem azul.
func (p *Pagina) Info(texto string) { p.mensagem("info", texto) }

func (p *Pagina) mensagem(tipo, texto string) {
	p.mensagens = append(p.mensagens, mensagem{tipo, texto})
	p.addHTML(htmlMensagem(tipo, texto))
}

// Metrica mostra um "cartão" com um número em destaque. Ex: p.Metrica("Produtos", 42)
// Várias métricas seguidas ficam lado a lado.
func (p *Pagina) Metrica(rotulo string, valor any) {
	p.elementos = append(p.elementos, elemento{tipo: "metrica", rotulo: rotulo, valor: fmt.Sprint(valor)})
}

// ---------- Campos (onde a pessoa digita) ----------

// Campo cria uma caixa de texto e devolve o que foi digitado.
func (p *Pagina) Campo(rotulo string) string { return p.addCampo("text", rotulo, nil) }

// CampoSenha cria uma caixa de senha (mostra bolinhas no lugar das letras).
// A senha nunca volta preenchida na tela.
func (p *Pagina) CampoSenha(rotulo string) string { return p.addCampo("password", rotulo, nil) }

// CampoEmail cria uma caixa para e-mail.
func (p *Pagina) CampoEmail(rotulo string) string { return p.addCampo("email", rotulo, nil) }

// CampoNumero cria uma caixa para números inteiros. Devolve 0 se estiver vazio.
func (p *Pagina) CampoNumero(rotulo string) int {
	texto := p.addCampo("number", rotulo, nil)
	n, _ := strconv.Atoi(strings.TrimSpace(texto))
	return n
}

// CampoDecimal cria uma caixa para números com vírgula (preço, peso...). Aceita "12,50" ou "12.50".
func (p *Pagina) CampoDecimal(rotulo string) float64 {
	texto := p.addCampo("decimal", rotulo, nil)
	texto = strings.ReplaceAll(strings.TrimSpace(texto), ",", ".")
	n, _ := strconv.ParseFloat(texto, 64)
	return n
}

// AreaTexto cria uma caixa grande, para textos longos (observações, descrição...).
func (p *Pagina) AreaTexto(rotulo string) string { return p.addCampo("textarea", rotulo, nil) }

// Selecao cria uma lista de opções e devolve a escolhida.
//
//	categoria := p.Selecao("Categoria", "Papelaria", "Limpeza", "Alimentos")
func (p *Pagina) Selecao(rotulo string, opcoes ...string) string {
	return p.addCampo("select", rotulo, opcoes)
}

// Marcar cria uma caixinha de marcar (checkbox). Devolve true se estiver marcada.
func (p *Pagina) Marcar(rotulo string) bool { return p.addCampo("checkbox", rotulo, nil) == "sim" }

func (p *Pagina) addCampo(tipo, rotulo string, opcoes []string) string {
	nome := p.nomeUnico("c_" + slug(rotulo))
	valor := ""
	if p.enviado {
		valor = p.r.PostFormValue(nome)
	}
	if tipo == "select" && valor == "" && len(opcoes) > 0 {
		valor = opcoes[0]
	}
	if tipo == "select" && !contem(opcoes, valor) {
		valor = "" // ninguém pode inventar uma opção que não está na lista
	}
	c := &campo{tipo: tipo, rotulo: rotulo, nome: nome, valor: valor, opcoes: opcoes}
	p.elementos = append(p.elementos, elemento{tipo: "campo", campo: c})
	return strings.TrimSpace(valor)
}

// ---------- Botões ----------

// Botao cria um botão. Devolve true na vez em que ele foi clicado.
//
//	if p.Botao("Salvar") {
//	    // isso só roda quando clicarem em Salvar
//	}
func (p *Pagina) Botao(texto string) bool {
	nome := p.nomeUnico("b_" + slug(texto))
	p.addHTML(`<button type="submit" name="_botao" value="` + esc(nome) + `">` + esc(texto) + `</button>`)
	return p.enviado && p.r.PostFormValue("_botao") == nome
}

// ---------- Tabelas ----------

// Tabela mostra uma lista de registros do banco.
// Escolha as colunas e, se quiser, dê um nome bonito com "coluna:Nome".
//
//	p.Tabela(produtos, "nome:Produto", "quantidade:Qtd", "preco:Preço")
//
// Sem colunas, mostra todas.
func (p *Pagina) Tabela(dados []banco.Dados, colunas ...string) {
	p.addHTML(montarTabela(dados, colunas, "", ""))
}

// TabelaComBotao mostra a tabela com um botão em cada linha (ex: "Excluir").
// Devolve o id da linha clicada, ou 0 se ninguém clicou.
//
//	if id := p.TabelaComBotao(produtos, "Excluir", "nome", "quantidade"); id != 0 {
//	    db.Excluir("produtos", id)
//	    p.Sucesso("Produto excluído!")
//	    p.Recarregar()
//	}
func (p *Pagina) TabelaComBotao(dados []banco.Dados, textoBotao string, colunas ...string) int64 {
	nome := p.nomeUnico("t_" + slug(textoBotao))
	p.addHTML(montarTabela(dados, colunas, textoBotao, nome))
	if !p.enviado {
		return 0
	}
	valor := p.r.PostFormValue("_botao")
	if !strings.HasPrefix(valor, nome+":") {
		return 0
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(valor, nome+":"), 10, 64)
	// segurança: só aceita ids que estavam na tabela mostrada
	for _, linha := range dados {
		if linha.ID() == id {
			return id
		}
	}
	return 0
}

// ---------- Controle ----------

// Recarregar para a página aqui e abre ela de novo, limpinha (campos vazios,
// tabelas atualizadas). As mensagens de Sucesso/Erro/Aviso continuam aparecendo.
// Use depois de salvar ou excluir alguma coisa.
func (p *Pagina) Recarregar() { panic(sinalRecarregar{}) }

// IrPara leva a pessoa para outra página. Ex: p.IrPara("/estoque")
func (p *Pagina) IrPara(endereco string) { panic(sinalRedirecionar{endereco}) }

// Usuario devolve quem está logado, ou nil se ninguém estiver.
func (p *Pagina) Usuario() *Usuario { return p.usuario }

// Requisicao dá acesso à requisição HTTP original (para usos avançados).
func (p *Pagina) Requisicao() *http.Request { return p.r }

// ---------- Ajudantes ----------

// Dinheiro formata um número como dinheiro brasileiro. Ex: tela.Dinheiro(1234.5) -> "R$ 1.234,50"
func Dinheiro(valor float64) string { return "R$ " + formatarDecimal(valor) }

func (p *Pagina) addHTML(h string) {
	p.elementos = append(p.elementos, elemento{tipo: "html", html: h})
}

func (p *Pagina) nomeUnico(base string) string {
	p.nomes[base]++
	if p.nomes[base] == 1 {
		return base
	}
	return base + "_" + strconv.Itoa(p.nomes[base])
}

func montarTabela(dados []banco.Dados, colunas []string, textoBotao, nomeBotao string) string {
	if len(dados) == 0 {
		return `<p class="vazio">Nada por aqui ainda.</p>`
	}
	if len(colunas) == 0 {
		colunas = colunasDe(dados[0])
	}
	var b strings.Builder
	b.WriteString(`<div class="overflow-auto"><table class="striped"><thead><tr>`)
	chaves := make([]string, len(colunas))
	for i, c := range colunas {
		chave, titulo, temTitulo := strings.Cut(c, ":")
		if !temTitulo {
			titulo = bonito(chave)
		}
		chaves[i] = chave
		b.WriteString("<th>" + esc(titulo) + "</th>")
	}
	if textoBotao != "" {
		b.WriteString("<th></th>")
	}
	b.WriteString("</tr></thead><tbody>")
	for _, linha := range dados {
		b.WriteString("<tr>")
		for _, chave := range chaves {
			b.WriteString("<td>" + esc(formatarCelula(linha[chave], linha, chave)) + "</td>")
		}
		if textoBotao != "" {
			confirmar := ""
			t := strings.ToLower(textoBotao)
			if strings.Contains(t, "exclu") || strings.Contains(t, "apag") || strings.Contains(t, "remov") {
				confirmar = ` onclick="return confirm('Tem certeza?')"`
			}
			b.WriteString(fmt.Sprintf(`<td class="acao"><button type="submit" class="secondary outline pequeno" name="_botao" value="%s:%d"%s>%s</button></td>`,
				esc(nomeBotao), linha.ID(), confirmar, esc(textoBotao)))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></div>")
	return b.String()
}

func colunasDe(linha banco.Dados) []string {
	cols := []string{}
	if _, ok := linha["id"]; ok {
		cols = append(cols, "id")
	}
	resto := []string{}
	for c := range linha {
		if c != "id" && c != "criado_em" && !strings.Contains(c, "senha") {
			resto = append(resto, c)
		}
	}
	sort.Strings(resto)
	cols = append(cols, resto...)
	if _, ok := linha["criado_em"]; ok {
		cols = append(cols, "criado_em")
	}
	return cols
}

func formatarCelula(v any, linha banco.Dados, chave string) string {
	if f, ok := v.(float64); ok {
		return formatarDecimal(f)
	}
	return linha.Texto(chave)
}

func formatarDecimal(v float64) string {
	negativo := v < 0
	if negativo {
		v = -v
	}
	texto := strconv.FormatFloat(v, 'f', 2, 64)
	inteiro, centavos, _ := strings.Cut(texto, ".")
	var b strings.Builder
	for i, ch := range inteiro {
		if i > 0 && (len(inteiro)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	resultado := b.String() + "," + centavos
	if negativo {
		resultado = "-" + resultado
	}
	return resultado
}

func bonito(coluna string) string {
	t := strings.ReplaceAll(coluna, "_", " ")
	if t == "id" {
		return "ID"
	}
	if t == "criado em" {
		return "Criado em"
	}
	if t == "" {
		return t
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

func esc(s string) string { return html.EscapeString(s) }

func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}

func contem(lista []string, v string) bool {
	for _, x := range lista {
		if x == v {
			return true
		}
	}
	return false
}
