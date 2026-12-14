// Instalador da vitrine. Roda direto do GitHub, sem baixar nada antes:
//
//	go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest              para todos os usuários (padrão)
//	go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest --usuario    só para você
//	go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest --desinstalar
//
//	go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest --desinstalar --tudo
//
// Para todos os usuários, tudo fica na pasta do Go da máquina: C:\ProgramData\Go
// (bin\ com o comando vitrine e mod\ com a biblioteca e as dependências).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
)

const modulo = "github.com/RichardLhamas99/vitrine"

// opcoes guarda o que foi pedido na linha de comando.
type opcoes struct {
	usuario     bool   // instalar só para quem está usando
	desinstalar bool   // desfazer a instalação
	tudo        bool   // ao desinstalar, remover também a pasta do Go da máquina inteira
	elevado     bool   // uso interno: já é a cópia rodando como administrador
	goExe       string // uso interno: caminho do go, passado para a cópia administradora
	versao      string // qual versão da vitrine instalar
	cacheUser   string // uso interno: cache de módulos do usuário (para reaproveitar downloads)
	binUsuario  string // uso interno: pasta bin do usuário (para remover a cópia antiga)
}

func main() {
	var o opcoes
	flag.BoolVar(&o.usuario, "usuario", false, "instala só para o seu usuário (sem administrador)")
	flag.BoolVar(&o.usuario, "user", false, "o mesmo que --usuario")
	flag.BoolVar(&o.desinstalar, "desinstalar", false, "remove a vitrine")
	flag.BoolVar(&o.tudo, "tudo", false, "com --desinstalar: remove também a pasta C:\\ProgramData\\Go inteira e as variáveis")
	flag.BoolVar(&o.elevado, "elevado", false, "uso interno")
	flag.StringVar(&o.goExe, "go", "", "uso interno")
	flag.StringVar(&o.versao, "versao", "", "versão da vitrine (padrão: a mesma deste instalador)")
	flag.StringVar(&o.cacheUser, "cache-usuario", "", "uso interno")
	flag.StringVar(&o.binUsuario, "bin-usuario", "", "uso interno")
	flag.Parse()

	if err := executar(o); err != nil {
		fmt.Fprintln(os.Stderr, "\nErro:", err)
		if o.elevado {
			esperarEnter()
		}
		os.Exit(1)
	}
	if o.elevado {
		esperarEnter()
	}
}

func executar(o opcoes) error {
	if o.versao == "" {
		o.versao = versaoDesteInstalador()
	}
	if o.goExe == "" {
		caminho, err := exec.LookPath("go")
		if err != nil {
			return fmt.Errorf("não achei o Go. Instale em https://go.dev/dl e abra o terminal de novo")
		}
		o.goExe = caminho
	}
	if o.cacheUser == "" {
		o.cacheUser = goEnv(o.goExe, "GOMODCACHE")
	}
	if o.binUsuario == "" {
		casa, _ := os.UserHomeDir()
		o.binUsuario = filepath.Join(casa, "go", "bin")
	}

	switch {
	case o.usuario && o.desinstalar:
		return desinstalarUsuario(o)
	case o.usuario:
		return instalarUsuario(o)
	case o.desinstalar:
		return comoAdministrador(o, desinstalarMaquina)
	default:
		return comoAdministrador(o, instalarMaquina)
	}
}

// ---------- Só para o usuário ----------

func instalarUsuario(o opcoes) error {
	casa, _ := os.UserHomeDir()
	bin := filepath.Join(casa, "go", "bin")
	fmt.Printf("\nInstalando a vitrine %s só para o seu usuário...\n\n", o.versao)
	env := ambiente(map[string]string{
		"GOBIN":      bin,
		"GOMODCACHE": filepath.Join(casa, "go", "pkg", "mod"),
	})
	if err := goInstall(o.goExe, o.versao, env); err != nil {
		return err
	}
	fmt.Printf(`
Pronto! A vitrine foi instalada para o seu usuário.

  Comando:   %s
  Bibliotecas: %s

Feche e abra o terminal e confira com:  vitrine versao
`, filepath.Join(bin, nomeExe("vitrine")), filepath.Join(casa, "go", "pkg", "mod"))
	return nil
}

func desinstalarUsuario(o opcoes) error {
	exe := filepath.Join(o.binUsuario, nomeExe("vitrine"))
	if err := os.Remove(exe); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("não consegui apagar %s (a vitrine está rodando? feche-a e tente de novo): %w", exe, err)
	}
	fmt.Printf(`
Pronto! O comando vitrine foi removido do seu usuário (%s).

As bibliotecas baixadas continuam no cache do Go, porque outros projetos podem usá-las.
Para limpar o cache inteiro:  go clean -modcache
`, exe)
	return nil
}

// ---------- Ajudantes ----------

// versaoDesteInstalador descobre qual versão está rodando (ex: v0.1.2),
// para instalar a vitrine da mesma versão.
func versaoDesteInstalador() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		v := info.Main.Version
		if v != "" && v != "(devel)" {
			return v
		}
	}
	return "latest"
}

func goEnv(goExe, nome string) string {
	saida, err := exec.Command(goExe, "env", nome).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(saida))
}

func goInstall(goExe, versao string, env []string) error {
	cmd := exec.Command(goExe, "install", modulo+"/cmd/vitrine@"+versao)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("o go install falhou (veja a mensagem acima): %w", err)
	}
	return nil
}

// ambiente devolve as variáveis atuais, trocando as que foram pedidas.
func ambiente(trocar map[string]string) []string {
	var env []string
	for _, linha := range os.Environ() {
		nome, _, _ := strings.Cut(linha, "=")
		if _, troca := trocar[strings.ToUpper(nome)]; troca {
			continue
		}
		if strings.EqualFold(nome, "GOFLAGS") {
			continue // nada de configuração estranha atrapalhando a instalação
		}
		env = append(env, linha)
	}
	for nome, valor := range trocar {
		env = append(env, nome+"="+valor)
	}
	return env
}

func esperarEnter() {
	fmt.Print("\nAperte Enter para fechar esta janela...")
	fmt.Scanln()
}
