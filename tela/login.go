package tela

// Este arquivo cuida de cadastro de usuário, login e logout.
// As senhas NUNCA são guardadas como texto: viram um "hash" (uma impressão digital
// embaralhada que não dá pra desfazer). No login, a gente embaralha a senha digitada
// do mesmo jeito e compara as impressões digitais.

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/RichardLhamas99/vitrine/banco"
)

// Usuario é quem está logado no sistema.
type Usuario struct {
	ID    int64
	Nome  string
	Email string
}

const (
	duracaoSessao = 7 * 24 * time.Hour // o login dura 7 dias
	iteracoes     = 600_000            // quantas vezes a senha é embaralhada (mais = mais seguro)
	nomeCookie    = "sessao"
)

// AtivarLogin liga o sistema de usuários: cria as tabelas "usuarios" e "sessoes"
// e as páginas /entrar, /cadastro e /sair.
func (a *App) AtivarLogin(db *banco.Banco) {
	a.db = db
	a.login = true

	if err := db.CriarTabela("usuarios",
		"nome TEXTO OBRIGATORIO",
		"email TEXTO UNICO OBRIGATORIO",
		"senha_hash TEXTO OBRIGATORIO",
	); err != nil {
		log.Fatal(err)
	}
	if err := db.CriarTabela("sessoes",
		"token TEXTO UNICO OBRIGATORIO",
		"usuario_id NUMERO OBRIGATORIO REF(usuarios)",
		"expira DATA OBRIGATORIO",
	); err != nil {
		log.Fatal(err)
	}

	a.registrar("/entrar", "Entrar", regraAberta, false, a.paginaEntrar)
	a.registrar("/cadastro", "Criar conta", regraAberta, false, a.paginaCadastro)
	a.mux.HandleFunc("/sair", a.sair)
}

// CriarUsuario cadastra um usuário direto pelo código (ex: um admin inicial).
// Se o e-mail já existir, não faz nada.
func (a *App) CriarUsuario(nome, email, senha string) error {
	if a.db == nil {
		return errors.New("chame app.AtivarLogin(db) antes de app.CriarUsuario")
	}
	email = normalizarEmail(email)
	if _, achou, _ := a.db.BuscarUm("usuarios", "email", email); achou {
		return nil
	}
	_, err := a.cadastrar(nome, email, senha)
	return err
}

// ---------- Páginas prontas ----------

func (a *App) paginaEntrar(p *Pagina) {
	if p.Usuario() != nil {
		p.IrPara(a.inicial)
	}
	p.Titulo("Entrar")
	email := p.CampoEmail("E-mail")
	senha := p.CampoSenha("Senha")

	if p.Botao("Entrar") {
		usuario, err := a.autenticar(email, senha)
		if err != nil {
			p.Erro(err)
		} else {
			a.criarSessao(p.w, p.r, usuario.ID)
			p.Sucesso("Bem-vindo(a), " + usuario.Nome + "!")
			p.IrPara(a.inicial)
		}
	}
	p.Link("Ainda não tem conta? Crie uma aqui", "/cadastro")
}

func (a *App) paginaCadastro(p *Pagina) {
	if p.Usuario() != nil {
		p.IrPara(a.inicial)
	}
	p.Titulo("Criar conta")
	nome := p.Campo("Nome")
	email := p.CampoEmail("E-mail")
	senha := p.CampoSenha("Senha (mínimo 6 caracteres)")
	confirmar := p.CampoSenha("Repita a senha")

	if p.Botao("Criar conta") {
		if senha != confirmar {
			p.Erro("As senhas não são iguais.")
		} else if id, err := a.cadastrar(nome, email, senha); err != nil {
			p.Erro(err)
		} else {
			a.criarSessao(p.w, p.r, id)
			p.Sucesso("Conta criada! Você já está dentro.")
			p.IrPara(a.inicial)
		}
	}
	p.Link("Já tem conta? Entrar", "/entrar")
}

func (a *App) sair(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(nomeCookie); err == nil {
		if sessao, achou, _ := a.db.BuscarUm("sessoes", "token", hashToken(c.Value)); achou {
			a.db.Excluir("sessoes", sessao.ID())
		}
	}
	http.SetCookie(w, &http.Cookie{Name: nomeCookie, Value: "", Path: "/", MaxAge: -1})
	guardarMensagens(w, []mensagem{{"info", "Você saiu do sistema."}})
	http.Redirect(w, r, "/entrar", http.StatusSeeOther)
}

// ---------- Regras de cadastro e login ----------

func (a *App) cadastrar(nome, email, senha string) (int64, error) {
	nome = strings.TrimSpace(nome)
	email = normalizarEmail(email)
	switch {
	case nome == "":
		return 0, errors.New("preencha o nome")
	case !strings.Contains(email, "@") || !strings.Contains(email, "."):
		return 0, errors.New("e-mail inválido")
	case len([]rune(senha)) < 6:
		return 0, errors.New("a senha precisa ter pelo menos 6 caracteres")
	}
	hash, err := gerarHash(senha)
	if err != nil {
		return 0, err
	}
	id, err := a.db.Inserir("usuarios", banco.Dados{"nome": nome, "email": email, "senha_hash": hash})
	if err != nil && strings.Contains(err.Error(), "já existe") {
		return 0, errors.New("já existe uma conta com esse e-mail")
	}
	return id, err
}

var errLogin = errors.New("e-mail ou senha incorretos")

func (a *App) autenticar(email, senha string) (*Usuario, error) {
	linha, achou, err := a.db.BuscarUm("usuarios", "email", normalizarEmail(email))
	if err != nil {
		return nil, err
	}
	if !achou {
		conferirSenha(senha, hashFalso) // gasta o mesmo tempo, pra ninguém descobrir quais e-mails existem
		return nil, errLogin
	}
	if !conferirSenha(senha, linha.Texto("senha_hash")) {
		return nil, errLogin
	}
	return &Usuario{ID: linha.ID(), Nome: linha.Texto("nome"), Email: linha.Texto("email")}, nil
}

// ---------- Sessão (o "crachá" que o navegador guarda depois do login) ----------

func (a *App) criarSessao(w http.ResponseWriter, r *http.Request, usuarioID int64) {
	bruto := make([]byte, 32)
	rand.Read(bruto)
	token := hex.EncodeToString(bruto)

	a.db.Silencioso().Inserir("sessoes", banco.Dados{
		"token":      hashToken(token), // no banco fica só o hash do crachá
		"usuario_id": usuarioID,
		"expira":     time.Now().Add(duracaoSessao).UTC().Format(time.RFC3339),
	})
	http.SetCookie(w, &http.Cookie{
		Name: nomeCookie, Value: token, Path: "/",
		HttpOnly: true,                 // JavaScript não consegue ler
		SameSite: http.SameSiteLaxMode, // outros sites não conseguem usar
		Secure:   r.TLS != nil,
		MaxAge:   int(duracaoSessao.Seconds()),
	})
}

func (a *App) usuarioDaSessao(r *http.Request) *Usuario {
	c, err := r.Cookie(nomeCookie)
	if err != nil || c.Value == "" {
		return nil
	}
	db := a.db.Silencioso()
	sessao, achou, err := db.BuscarUm("sessoes", "token", hashToken(c.Value))
	if err != nil || !achou {
		return nil
	}
	expira, err := time.Parse(time.RFC3339, sessao.Texto("expira"))
	if err != nil || time.Now().After(expira) {
		db.Excluir("sessoes", sessao.ID())
		return nil
	}
	linha, achou, err := db.BuscarPorID("usuarios", sessao.Numero64("usuario_id"))
	if err != nil || !achou {
		return nil
	}
	return &Usuario{ID: linha.ID(), Nome: linha.Texto("nome"), Email: linha.Texto("email")}
}

// ---------- Senhas ----------

var hashFalso, _ = gerarHash("senha-que-ninguem-usa")

func gerarHash(senha string) (string, error) {
	sal := make([]byte, 16)
	rand.Read(sal)
	chave, err := pbkdf2.Key(sha256.New, senha, sal, iteracoes, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2$%d$%s$%s", iteracoes,
		base64.RawStdEncoding.EncodeToString(sal),
		base64.RawStdEncoding.EncodeToString(chave)), nil
}

func conferirSenha(senha, guardado string) bool {
	partes := strings.Split(guardado, "$")
	if len(partes) != 4 || partes[0] != "pbkdf2" {
		return false
	}
	n, err1 := strconv.Atoi(partes[1])
	sal, err2 := base64.RawStdEncoding.DecodeString(partes[2])
	esperado, err3 := base64.RawStdEncoding.DecodeString(partes[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return false
	}
	chave, err := pbkdf2.Key(sha256.New, senha, sal, n, len(esperado))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(chave, esperado) == 1
}

func hashToken(token string) string {
	soma := sha256.Sum256([]byte(token))
	return hex.EncodeToString(soma[:])
}

func normalizarEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }
