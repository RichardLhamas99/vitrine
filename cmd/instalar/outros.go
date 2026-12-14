//go:build !windows

package main

import "fmt"

func nomeExe(nome string) string { return nome }

// Em Linux e Mac, a instalação para a máquina toda ainda não é automática.
func comoAdministrador(o opcoes, _ func(opcoes) error) error {
	acao := "install github.com/RichardLhamas99/vitrine/cmd/vitrine@" + o.versao
	if o.desinstalar {
		fmt.Print("\nPara remover da máquina, como administrador:\n\n    sudo rm /usr/local/bin/vitrine\n\n")
		return nil
	}
	fmt.Printf(`
A instalação para todos os usuários é automática só no Windows, por enquanto.
Em Linux e Mac, rode como administrador:

    sudo env GOBIN=/usr/local/bin go %s

Ou instale só para você:

    go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest --usuario

`, acao)
	return nil
}

func instalarMaquina(o opcoes) error    { return comoAdministrador(o, nil) }
func desinstalarMaquina(o opcoes) error { return comoAdministrador(o, nil) }
