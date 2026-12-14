// Comando vitrine: cria, compila e roda projetos.
//
//	vitrine novo loja        cria a pasta "loja" com um projeto pronto
//	vitrine exemplo estoque  cria a pasta "estoque" com o sistema de estoque
//	vitrine rodar            compila em bin\<projeto>.exe, roda e abre o navegador
//	vitrine compilar         só compila, gerando bin\<projeto>.exe
//	vitrine versao           mostra a versão
package main

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/RichardLhamas99/vitrine"

	// Importa a biblioteca inteira (sem usar diretamente) para que o
	// "go install" já baixe e compile TODAS as dependências, como o SQLite.
	// Assim "vitrine novo" e "vitrine rodar" funcionam sem internet depois.
	_ "github.com/RichardLhamas99/vitrine/tela"
)

func main() {
	if len(os.Args) < 2 {
		ajuda()
		return
	}
	var err error
	switch os.Args[1] {
	case "novo":
		err = novo(argumento(2, "o nome do projeto, ex: vitrine novo loja"), modeloApp, false)
	case "exemplo":
		nome := "estoque"
		if len(os.Args) > 2 {
			nome = os.Args[2]
		}
		if nome != "estoque" {
			err = fmt.Errorf("só existe o exemplo \"estoque\" por enquanto")
			break
		}
		err = novo(nome, "", true)
	case "rodar":
		err = rodar()
	case "compilar":
		_, err = compilar()
	case "versao", "versão", "-v", "--version":
		fmt.Println("vitrine", vitrine.Versao)
	default:
		ajuda()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "\nErro:", err)
		os.Exit(1)
	}
}

func ajuda() {
	fmt.Print(`
vitrine ` + vitrine.Versao + ` — telas, banco e login em Go

Como usar:
  vitrine novo loja        cria a pasta "loja" com um projeto pronto pra editar
  vitrine exemplo estoque  cria a pasta "estoque" com o sistema de estoque completo
  vitrine rodar            dentro da pasta do projeto: compila, roda e abre o navegador
  vitrine compilar         dentro da pasta do projeto: só gera o bin\<projeto>.exe
  vitrine versao           mostra a versão instalada

`)
}

func argumento(i int, falta string) string {
	if len(os.Args) <= i {
		fmt.Fprintln(os.Stderr, "\nFaltou", falta)
		os.Exit(1)
	}
	return os.Args[i]
}

var nomeValido = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// novo cria a pasta do projeto e copia a biblioteca pra dentro. Não baixa nada:
// as dependências já vieram no "go install".
func novo(nome, app string, exemplo bool) error {
	if !nomeValido.MatchString(nome) {
		return fmt.Errorf("use só letras sem acento, números, - e _ no nome (ex: minha-loja)")
	}
	if _, err := os.Stat(nome); err == nil {
		return fmt.Errorf("já existe uma pasta chamada %q aqui", nome)
	}
	fmt.Printf("\nCriando o projeto %q...\n", nome)

	// 1. A biblioteca vai numa subpasta "vitrine" do projeto,
	//    junto com o go.mod e o go.sum que travam as versões das dependências.
	modLib, err := vitrine.Arquivos.ReadFile("go.mod")
	if err != nil {
		return err
	}
	sum, err := vitrine.Arquivos.ReadFile("go.sum")
	if err != nil {
		return err
	}
	err = fs.WalkDir(vitrine.Arquivos, ".", func(caminho string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(caminho, "exemplos/") {
			return err
		}
		conteudo, err := vitrine.Arquivos.ReadFile(caminho)
		if err != nil {
			return err
		}
		return escrever(filepath.Join(nome, "vitrine", filepath.FromSlash(caminho)), string(conteudo))
	})
	if err != nil {
		return err
	}

	// 2. O go.mod do projeto: as mesmas dependências travadas da biblioteca,
	//    mais a própria biblioteca apontando para a subpasta local.
	_, dependencias, _ := strings.Cut(string(modLib), "\n") // tudo menos a linha "module ..."
	dependencias = semRetract(dependencias)
	goMod := "module " + nome + "\n" + dependencias +
		"\nrequire " + vitrine.Modulo + " v0.0.0\n\nreplace " + vitrine.Modulo + " => ./vitrine\n"
	if err := escrever(filepath.Join(nome, "go.mod"), goMod); err != nil {
		return err
	}
	if err := escrever(filepath.Join(nome, "go.sum"), string(sum)); err != nil {
		return err
	}

	// 3. O .gitignore: o programa compilado e o banco de dados não vão pro Git.
	if err := escrever(filepath.Join(nome, ".gitignore"), "# Programa compilado\nbin/\n\n# Banco de dados (pode ter dados pessoais)\n*.db\n*.db-journal\n*.db-wal\n*.db-shm\n"); err != nil {
		return err
	}

	// 4. O app.go, onde a pessoa escreve o sistema dela.
	if exemplo {
		conteudo, err := vitrine.Arquivos.ReadFile("exemplos/estoque/main.go")
		if err != nil {
			return err
		}
		app = string(conteudo)
	} else {
		app = strings.ReplaceAll(app, "{{NOME}}", nome)
	}
	if err := escrever(filepath.Join(nome, "app.go"), app); err != nil {
		return err
	}

	fmt.Printf("\nPronto! Agora rode:\n\n    cd %s\n    vitrine rodar\n\nE edite o arquivo app.go pra montar o seu sistema.\n\n", nome)
	return nil
}

// compilar transforma o projeto da pasta atual em um programa: bin\<projeto>.exe.
// O caminho é sempre o mesmo, então o Firewall e o antivírus "conhecem" o programa.
func compilar() (string, error) {
	nome, err := nomeDoProjeto()
	if err != nil {
		return "", err
	}
	exe := filepath.Join("bin", nome)
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	fmt.Printf("\nCompilando %s...\n", exe)
	build := exec.Command("go", "build", "-o", exe, ".")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return "", fmt.Errorf("a compilação falhou (veja o erro acima). Se for \"acesso negado\", o sistema ainda está rodando em outra janela: feche-o com Ctrl+C e tente de novo")
	}
	abs, _ := filepath.Abs(exe)
	fmt.Println("Pronto:", abs)
	return exe, nil
}

// rodar compila o projeto da pasta atual, roda e pede pra abrir o navegador.
func rodar() error {
	exe, err := compilar()
	if err != nil {
		return err
	}
	// O Ctrl+C vai para o sistema; este comando só espera ele terminar.
	signal.Ignore(os.Interrupt)
	cmd := exec.Command(exe)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "VITRINE_ABRIR_NAVEGADOR=1")
	if err := cmd.Run(); err != nil {
		if _, saiu := err.(*exec.ExitError); saiu {
			return nil // o sistema foi desligado (Ctrl+C) ou parou com erro já mostrado acima
		}
		return err
	}
	return nil
}

// nomeDoProjeto lê o nome do módulo no go.mod da pasta atual.
func nomeDoProjeto() (string, error) {
	conteudo, err := os.ReadFile("go.mod")
	if err != nil {
		return "", fmt.Errorf("não achei um projeto aqui. Entre na pasta do projeto (cd nome-do-projeto) ou crie um com: vitrine novo nome")
	}
	for _, linha := range strings.Split(string(conteudo), "\n") {
		if modulo, ok := strings.CutPrefix(strings.TrimSpace(linha), "module "); ok {
			return path.Base(strings.Trim(strings.TrimSpace(modulo), `"`)), nil
		}
	}
	return "", fmt.Errorf("o go.mod desta pasta não tem a linha \"module\"")
}

// semRetract tira do go.mod as linhas "retract": elas valem só para a biblioteca
// (avisam quais versões antigas não usar), não para os projetos criados com ela.
func semRetract(goMod string) string {
	var fica []string
	dentro := false
	for _, linha := range strings.Split(goMod, "\n") {
		t := strings.TrimSpace(linha)
		switch {
		case dentro:
			if t == ")" {
				dentro = false
			}
		case strings.HasPrefix(t, "retract ("):
			dentro = true
		case strings.HasPrefix(t, "retract "):
		default:
			fica = append(fica, linha)
		}
	}
	return strings.Join(fica, "\n")
}

func escrever(caminho, conteudo string) error {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return err
	}
	return os.WriteFile(caminho, []byte(conteudo), 0o644)
}

const modeloApp = `package main

import (
	"github.com/RichardLhamas99/vitrine/banco"
	"github.com/RichardLhamas99/vitrine/tela"
)

func main() {
	// O banco de dados: um arquivo só, criado sozinho na primeira vez.
	db := banco.Abrir("dados.db")
	defer db.Fechar()
	db.MostrarSQL(true) // mostra no terminal o SQL que roda por baixo

	db.CriarTabela("recados", "texto TEXTO OBRIGATORIO")

	app := tela.NovoApp("{{NOME}}")

	// Quer login? Tire as duas barras (//) da linha de baixo
	// e troque app.Pagina por app.PaginaProtegida.
	// app.AtivarLogin(db)

	app.Pagina("/", "Início", func(p *tela.Pagina) {
		p.Titulo("Olá!")
		p.Texto("Este é o seu projeto. Edite o arquivo app.go, salve, e rode de novo.")

		texto := p.Campo("Deixe um recado")
		if p.Botao("Salvar") {
			if texto == "" {
				p.Erro("Escreva alguma coisa antes de salvar.")
			} else {
				db.Inserir("recados", banco.Dados{"texto": texto})
				p.Sucesso("Recado salvo!")
				p.Recarregar()
			}
		}

		recados, _ := db.Listar("recados")
		p.Tabela(recados, "texto:Recado", "criado_em:Quando")
	})

	app.PaginaDoBanco(db) // página pronta com o diagrama e o SQL

	app.Rodar(":8080")
}
`
