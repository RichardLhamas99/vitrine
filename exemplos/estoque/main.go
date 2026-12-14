// Sistema de Estoque: exemplo completo usando a biblioteca.
//
// Para rodar (dentro da pasta vitrine):
//
//	go run ./exemplos/estoque
//
// Depois abra http://localhost:8080 no navegador.
package main

import (
	"github.com/RichardLhamas99/vitrine/banco"
	"github.com/RichardLhamas99/vitrine/tela"
)

func main() {
	// 1. Banco de dados: um arquivo só, criado automaticamente.
	db := banco.Abrir("estoque.db")
	defer db.Fechar()
	db.MostrarSQL(true) // mostra no terminal todo SQL que roda (ótimo pra aprender)

	// 2. O sistema e o login (cria as tabelas "usuarios" e "sessoes").
	app := tela.NovoApp("Estoque")
	app.AtivarLogin(db)

	// 3. A tabela de produtos. "criado_por" liga cada produto a quem cadastrou.
	err := db.CriarTabela("produtos",
		"nome TEXTO OBRIGATORIO",
		"categoria TEXTO",
		"quantidade NUMERO",
		"preco DINHEIRO",
		"criado_por NUMERO REF(usuarios)",
	)
	if err != nil {
		panic(err)
	}

	// 4. As páginas.
	app.PaginaProtegida("/", "Consultar estoque", func(p *tela.Pagina) {
		consultarEstoque(p, db)
	})
	app.PaginaProtegida("/cadastrar", "Cadastrar produto", func(p *tela.Pagina) {
		cadastrarProduto(p, db)
	})
	app.PaginaDoBanco(db) // página pronta com diagrama e código SQL

	// 5. Liga o servidor.
	app.Rodar(":8080")
}

func consultarEstoque(p *tela.Pagina, db *banco.Banco) {
	p.Titulo("Estoque")

	// Números do topo
	resumo, err := db.SQL(`SELECT COUNT(*) AS produtos,
	                              COALESCE(SUM(quantidade), 0) AS itens,
	                              COALESCE(SUM(quantidade * preco), 0) AS valor
	                       FROM produtos`)
	if err != nil {
		p.Erro(err)
		return
	}
	acabando, _ := db.SQL("SELECT id FROM produtos WHERE quantidade < ?", 5)

	p.Metrica("Produtos", resumo[0].Numero("produtos"))
	p.Metrica("Itens em estoque", resumo[0].Numero("itens"))
	p.Metrica("Valor total", tela.Dinheiro(resumo[0].Decimal("valor")))
	p.Metrica("Acabando (menos de 5)", len(acabando))

	// Busca
	busca := p.Campo("Buscar pelo nome")
	p.Botao("Buscar")

	var produtos []banco.Dados
	if busca != "" {
		produtos, err = db.Pesquisar("produtos", "nome", busca)
	} else {
		produtos, err = db.Listar("produtos")
	}
	if err != nil {
		p.Erro(err)
		return
	}

	// Tabela com botão de excluir em cada linha
	id := p.TabelaComBotao(produtos, "Excluir",
		"id:Código", "nome:Produto", "categoria:Categoria", "quantidade:Qtd", "preco:Preço (R$)", "criado_em:Cadastrado em")

	if id != 0 {
		if err := db.Excluir("produtos", id); err != nil {
			p.Erro(err)
		} else {
			p.Sucesso("Produto excluído!")
			p.Recarregar()
		}
	}
}

func cadastrarProduto(p *tela.Pagina, db *banco.Banco) {
	p.Titulo("Cadastrar produto")

	nome := p.Campo("Nome do produto")
	categoria := p.Selecao("Categoria", "Papelaria", "Limpeza", "Alimentos", "Eletrônicos", "Outros")
	quantidade := p.CampoNumero("Quantidade")
	preco := p.CampoDecimal("Preço unitário (R$)")

	if p.Botao("Cadastrar") {
		switch {
		case nome == "":
			p.Erro("Preencha o nome do produto.")
		case quantidade < 0:
			p.Erro("A quantidade não pode ser negativa.")
		case preco < 0:
			p.Erro("O preço não pode ser negativo.")
		default:
			_, err := db.Inserir("produtos", banco.Dados{
				"nome":       nome,
				"categoria":  categoria,
				"quantidade": quantidade,
				"preco":      preco,
				"criado_por": p.Usuario().ID,
			})
			if err != nil {
				p.Erro(err)
			} else {
				p.Sucesso("Produto \"" + nome + "\" cadastrado!")
				p.Recarregar()
			}
		}
	}
}
