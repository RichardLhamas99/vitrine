// Pacote tela: monte telas web escrevendo só Go.
//
// Exemplo completo:
//
//	app := tela.NovoApp("Meu Sistema")
//	app.Pagina("/", "Início", func(p *tela.Pagina) {
//	    p.Titulo("Olá!")
//	    nome := p.Campo("Seu nome")
//	    if p.Botao("Enviar") {
//	        p.Sucesso("Oi, " + nome + "!")
//	    }
//	})
//	app.Rodar(":8080")
package tela

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/RichardLhamas99/vitrine/banco"
)

// App é o seu sistema: um conjunto de páginas com um menu em cima.
type App struct {
	nome    string
	mux     *http.ServeMux
	menu    []itemMenu
	db      *banco.Banco
	login   bool
	inicial string
}

type itemMenu struct {
	caminho, titulo string
	regra           regra
}

// regra diz quem pode ver uma página.
type regra int

const (
	regraAberta  regra = iota // qualquer pessoa
	regraLogin                // só quem fez login
	regraSeLogin              // só quem fez login, SE o login estiver ativo
)

func (a *App) ehProtegida(r regra) bool {
	return r == regraLogin || (r == regraSeLogin && a.login)
}

// NovoApp cria um sistema novo com o nome que aparece no topo.
func NovoApp(nome string) *App {
	return &App{nome: nome, mux: http.NewServeMux()}
}

// Pagina cria uma página aberta (qualquer pessoa vê).
//
//	app.Pagina("/sobre", "Sobre", func(p *tela.Pagina) { ... })
func (a *App) Pagina(caminho, titulo string, montar func(p *Pagina)) {
	a.registrarComRegra(caminho, titulo, regraAberta, montar)
}

// PaginaProtegida cria uma página que só quem fez login vê.
// Quem não estiver logado é mandado para a tela de login.
func (a *App) PaginaProtegida(caminho, titulo string, montar func(p *Pagina)) {
	a.registrarComRegra(caminho, titulo, regraLogin, montar)
}

func (a *App) registrarComRegra(caminho, titulo string, quem regra, montar func(p *Pagina)) {
	a.registrar(caminho, titulo, quem, true, montar)
}

func (a *App) registrar(caminho, titulo string, quem regra, noMenu bool, montar func(p *Pagina)) {
	if !strings.HasPrefix(caminho, "/") {
		caminho = "/" + caminho
	}
	if noMenu {
		a.menu = append(a.menu, itemMenu{caminho, titulo, quem})
		if a.inicial == "" {
			a.inicial = caminho
		}
	}
	padrao := caminho
	if caminho == "/" {
		padrao = "/{$}" // só a raiz exata, não "qualquer coisa"
	}
	a.mux.HandleFunc(padrao, func(w http.ResponseWriter, r *http.Request) {
		a.atender(w, r, titulo, a.ehProtegida(quem), montar)
	})
}

// Rodar liga o servidor só no SEU computador (ninguém da rede acessa).
// Depois é só abrir o navegador no endereço mostrado.
//
//	app.Rodar(":8080")  // abre em http://localhost:8080
func (a *App) Rodar(endereco string) { a.ligar(endereco, false) }

// RodarNaRede liga o servidor para a rede toda: outros computadores e
// celulares no mesmo Wi-Fi conseguem abrir o sistema.
// O Windows vai perguntar se libera no Firewall.
//
//	app.RodarNaRede(":8080")
func (a *App) RodarNaRede(endereco string) { a.ligar(endereco, true) }

func (a *App) ligar(endereco string, naRede bool) {
	if a.inicial == "" {
		log.Fatal("tela: crie pelo menos uma página com app.Pagina antes de app.Rodar")
	}
	if a.inicial != "/" {
		inicio := a.inicial
		a.mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, inicio, http.StatusSeeOther)
		})
	}
	escuta := endereco
	url := endereco
	if strings.HasPrefix(endereco, ":") {
		url = "localhost" + endereco
		if !naRede {
			escuta = "127.0.0.1" + endereco // só este computador: o Firewall nem pergunta
		}
	}
	ouvinte, err := net.Listen("tcp", escuta)
	if err != nil {
		log.Fatalf("tela: não consegui usar o endereço %s (outro programa já está usando?): %v", endereco, err)
	}
	fmt.Printf("\n  %s está no ar.\n  Abra no navegador: http://%s\n", a.nome, url)
	if naRede && strings.HasPrefix(endereco, ":") {
		for _, ip := range ipsDaRede() {
			fmt.Printf("  Na rede (outros computadores e celulares): http://%s%s\n", ip, endereco)
		}
	}
	fmt.Print("  Para desligar, aperte Ctrl+C aqui.\n\n")
	if os.Getenv("VITRINE_ABRIR_NAVEGADOR") == "1" {
		abrirNavegador("http://" + url)
	}
	log.Fatal(http.Serve(ouvinte, a.mux))
}

// ipsDaRede devolve os endereços IPv4 deste computador na rede local.
func ipsDaRede() []string {
	var ips []string
	enderecos, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, e := range enderecos {
		if rede, ok := e.(*net.IPNet); ok && !rede.IP.IsLoopback() && rede.IP.To4() != nil && !rede.IP.IsLinkLocalUnicast() {
			ips = append(ips, rede.IP.String())
		}
	}
	return ips
}

// atender roda a função da página e devolve o HTML pronto.
func (a *App) atender(w http.ResponseWriter, r *http.Request, titulo string, protegida bool, montar func(p *Pagina)) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // no máximo 1 MB por envio

	p := &Pagina{w: w, r: r, app: a, nomes: map[string]int{}}
	if a.login {
		p.usuario = a.usuarioDaSessao(r)
	}
	if protegida {
		if !a.login {
			p.Erro("Esta página é protegida, mas o login não foi ativado. Chame app.AtivarLogin(db) no main.")
			a.desenhar(w, r, p, titulo, nil)
			return
		}
		if p.usuario == nil {
			http.Redirect(w, r, "/entrar", http.StatusSeeOther)
			return
		}
	}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err == nil && r.PostFormValue("_botao") != "" {
			p.enviado = true
		}
	}

	// Mensagens que vieram de um Recarregar() anterior
	anteriores := lerMensagens(w, r)

	if a.rodarPagina(w, r, p, montar) {
		return // a página pediu para recarregar ou ir para outro lugar
	}
	a.desenhar(w, r, p, titulo, anteriores)
}

// rodarPagina executa a função do usuário, tratando Recarregar, IrPara e erros.
// Devolve true se já respondeu (redirecionou).
func (a *App) rodarPagina(w http.ResponseWriter, r *http.Request, p *Pagina, montar func(p *Pagina)) (respondeu bool) {
	defer func() {
		rec := recover()
		switch sinal := rec.(type) {
		case nil:
			return
		case sinalRecarregar:
			guardarMensagens(w, p.mensagens)
			http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
			respondeu = true
		case sinalRedirecionar:
			guardarMensagens(w, p.mensagens)
			http.Redirect(w, r, sinal.url, http.StatusSeeOther)
			respondeu = true
		default:
			log.Printf("ERRO na página %s: %v", r.URL.Path, rec)
			p.Erro(fmt.Sprintf("Deu um erro no código desta página: %v (veja o terminal)", rec))
			respondeu = false
		}
	}()
	montar(p)
	return false
}

// ---------- Mensagens que sobrevivem ao Recarregar (guardadas num cookie) ----------

func guardarMensagens(w http.ResponseWriter, msgs []mensagem) {
	if len(msgs) == 0 {
		return
	}
	dados, _ := json.Marshal(msgs)
	http.SetCookie(w, &http.Cookie{
		Name: "_mensagens", Value: base64.RawURLEncoding.EncodeToString(dados),
		Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 60,
	})
}

func lerMensagens(w http.ResponseWriter, r *http.Request) []mensagem {
	c, err := r.Cookie("_mensagens")
	if err != nil {
		return nil
	}
	// apaga o cookie: a mensagem aparece uma vez só
	http.SetCookie(w, &http.Cookie{Name: "_mensagens", Value: "", Path: "/", MaxAge: -1})
	dados, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	var msgs []mensagem
	if json.Unmarshal(dados, &msgs) != nil {
		return nil
	}
	return msgs
}

// abrirNavegador abre o endereço no navegador padrão (usado pelo "vitrine rodar").
func abrirNavegador(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start()
}
