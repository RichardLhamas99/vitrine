// Pacote banco: um jeito fácil de usar banco de dados (SQLite) em Go.
//
// O banco inteiro fica em um arquivo só (ex: "estoque.db").
// Não precisa instalar nem configurar servidor nenhum.
//
// Exemplo:
//
//	db := banco.Abrir("estoque.db")
//	db.CriarTabela("produtos", "nome TEXTO", "quantidade NUMERO")
//	db.Inserir("produtos", banco.Dados{"nome": "Caneta", "quantidade": 10})
//	produtos, err := db.Listar("produtos")
package banco

import (
	"database/sql"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // o "motor" do SQLite, 100% Go (não precisa de C)
)

// Banco é a conexão com o arquivo do banco de dados.
type Banco struct {
	conexao   *sql.DB
	historico *historico
	mostrar   bool
}

// Dados é uma "linha" do banco: um mapa de nome da coluna -> valor.
// Ex: banco.Dados{"nome": "Caneta", "quantidade": 10}
type Dados map[string]any

// Abrir abre (ou cria, se não existir) o arquivo do banco de dados.
// Se der errado, o programa para e mostra o motivo, porque sem banco não dá pra continuar.
func Abrir(arquivo string) *Banco {
	conexao, err := sql.Open("sqlite", arquivo)
	if err != nil {
		log.Fatalf("banco: não consegui abrir %q: %v", arquivo, err)
	}
	// SQLite trabalha melhor com uma conexão por vez (evita o erro "database is locked").
	conexao.SetMaxOpenConns(1)

	if err := conexao.Ping(); err != nil {
		log.Fatalf("banco: não consegui acessar %q: %v", arquivo, err)
	}
	conexao.Exec("PRAGMA busy_timeout = 5000")
	conexao.Exec("PRAGMA foreign_keys = ON")

	return &Banco{conexao: conexao, historico: &historico{}}
}

// Fechar fecha o banco. Use com: defer db.Fechar()
func (b *Banco) Fechar() error {
	return b.conexao.Close()
}

// Tipos em português -> tipos do SQLite.
var tipos = map[string]string{
	"TEXTO":    "TEXT",
	"NUMERO":   "INTEGER",
	"NÚMERO":   "INTEGER",
	"INTEIRO":  "INTEGER",
	"DECIMAL":  "REAL",
	"DINHEIRO": "REAL",
	"DATA":     "TEXT",
	"SIMNAO":   "INTEGER",
}

// Modificadores em português -> SQL.
var modificadores = map[string]string{
	"UNICO":       "UNIQUE",
	"ÚNICO":       "UNIQUE",
	"OBRIGATORIO": "NOT NULL",
	"OBRIGATÓRIO": "NOT NULL",
}

// CriarTabela cria uma tabela, se ela ainda não existir.
// Toda tabela ganha automaticamente as colunas "id" e "criado_em".
//
// Cada coluna é escrita como "nome TIPO [MODIFICADORES]". Tipos aceitos:
// TEXTO, NUMERO, DECIMAL, DINHEIRO, DATA, SIMNAO.
// Modificadores: UNICO (não pode repetir), OBRIGATORIO (não pode ficar vazio)
// e REF(tabela), que liga a coluna ao id de outra tabela (aparece no diagrama).
//
//	db.CriarTabela("movimentacoes", "produto_id NUMERO REF(produtos)", "quantidade NUMERO")
//
//	db.CriarTabela("produtos", "nome TEXTO OBRIGATORIO", "quantidade NUMERO", "preco DINHEIRO")
func (b *Banco) CriarTabela(nome string, colunas ...string) error {
	if err := validarNome(nome); err != nil {
		return err
	}
	partes := []string{"id INTEGER PRIMARY KEY AUTOINCREMENT"}
	for _, coluna := range colunas {
		palavras := strings.Fields(coluna)
		if len(palavras) < 2 {
			return fmt.Errorf("banco: coluna %q precisa de nome e tipo, ex: \"nome TEXTO\"", coluna)
		}
		if err := validarNome(palavras[0]); err != nil {
			return err
		}
		tipo, ok := tipos[strings.ToUpper(palavras[1])]
		if !ok {
			return fmt.Errorf("banco: tipo %q desconhecido na coluna %q (use TEXTO, NUMERO, DECIMAL, DINHEIRO, DATA ou SIMNAO)", palavras[1], palavras[0])
		}
		def := palavras[0] + " " + tipo
		for _, m := range palavras[2:] {
			if alvo, ok := referencia(m); ok {
				if err := validarNome(alvo); err != nil {
					return err
				}
				def += " REFERENCES " + alvo + "(id) ON DELETE CASCADE"
				continue
			}
			sqlMod, ok := modificadores[strings.ToUpper(m)]
			if !ok {
				return fmt.Errorf("banco: modificador %q desconhecido na coluna %q (use UNICO, OBRIGATORIO ou REF(outra_tabela))", m, palavras[0])
			}
			def += " " + sqlMod
		}
		partes = append(partes, def)
	}
	partes = append(partes, "criado_em TEXT DEFAULT (datetime('now', 'localtime'))")

	comando := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (\n  %s\n)", nome, strings.Join(partes, ",\n  "))
	_, err := b.exec(comando)
	if err != nil {
		return fmt.Errorf("banco: erro ao criar tabela %q: %w", nome, err)
	}
	return nil
}

// Inserir adiciona uma linha na tabela e devolve o id que ela ganhou.
//
//	id, err := db.Inserir("produtos", banco.Dados{"nome": "Caneta", "quantidade": 10})
func (b *Banco) Inserir(tabela string, dados Dados) (int64, error) {
	if err := validarNome(tabela); err != nil {
		return 0, err
	}
	if len(dados) == 0 {
		return 0, fmt.Errorf("banco: nada para inserir em %q", tabela)
	}
	colunas, valores, err := separar(dados)
	if err != nil {
		return 0, err
	}
	interrogacoes := strings.TrimSuffix(strings.Repeat("?, ", len(colunas)), ", ")
	comando := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", tabela, strings.Join(colunas, ", "), interrogacoes)

	resultado, err := b.exec(comando, valores...)
	if err != nil {
		return 0, traduzirErro(err)
	}
	return resultado.LastInsertId()
}

// Listar devolve todas as linhas da tabela, da mais nova para a mais antiga.
func (b *Banco) Listar(tabela string) ([]Dados, error) {
	if err := validarNome(tabela); err != nil {
		return nil, err
	}
	return b.SQL(fmt.Sprintf("SELECT * FROM %s ORDER BY id DESC", tabela))
}

// Buscar devolve as linhas em que a coluna é igual ao valor.
//
//	baratos, err := db.Buscar("produtos", "categoria", "Papelaria")
func (b *Banco) Buscar(tabela, coluna string, valor any) ([]Dados, error) {
	if err := validarNome(tabela); err != nil {
		return nil, err
	}
	if err := validarNome(coluna); err != nil {
		return nil, err
	}
	return b.SQL(fmt.Sprintf("SELECT * FROM %s WHERE %s = ? ORDER BY id DESC", tabela, coluna), valor)
}

// Pesquisar devolve as linhas em que a coluna CONTÉM o texto (sem diferenciar maiúsculas).
// Ótimo para caixas de busca.
//
//	achados, err := db.Pesquisar("produtos", "nome", "cane")  // acha "Caneta azul"
func (b *Banco) Pesquisar(tabela, coluna, texto string) ([]Dados, error) {
	if err := validarNome(tabela); err != nil {
		return nil, err
	}
	if err := validarNome(coluna); err != nil {
		return nil, err
	}
	return b.SQL(fmt.Sprintf("SELECT * FROM %s WHERE %s LIKE ? ORDER BY id DESC", tabela, coluna), "%"+texto+"%")
}

// BuscarUm devolve a primeira linha em que a coluna é igual ao valor.
// O segundo retorno diz se achou (true) ou não (false).
//
//	usuario, achou, err := db.BuscarUm("usuarios", "email", "ana@email.com")
func (b *Banco) BuscarUm(tabela, coluna string, valor any) (Dados, bool, error) {
	linhas, err := b.Buscar(tabela, coluna, valor)
	if err != nil || len(linhas) == 0 {
		return nil, false, err
	}
	return linhas[0], true, nil
}

// BuscarPorID devolve a linha com aquele id.
func (b *Banco) BuscarPorID(tabela string, id int64) (Dados, bool, error) {
	return b.BuscarUm(tabela, "id", id)
}

// Atualizar muda os valores de uma linha (escolhida pelo id).
// Só as colunas que você passar são alteradas.
//
//	db.Atualizar("produtos", 3, banco.Dados{"quantidade": 25})
func (b *Banco) Atualizar(tabela string, id int64, dados Dados) error {
	if err := validarNome(tabela); err != nil {
		return err
	}
	if len(dados) == 0 {
		return nil
	}
	colunas, valores, err := separar(dados)
	if err != nil {
		return err
	}
	sets := make([]string, len(colunas))
	for i, c := range colunas {
		sets[i] = c + " = ?"
	}
	comando := fmt.Sprintf("UPDATE %s SET %s WHERE id = ?", tabela, strings.Join(sets, ", "))
	resultado, err := b.exec(comando, append(valores, id)...)
	if err != nil {
		return traduzirErro(err)
	}
	if n, _ := resultado.RowsAffected(); n == 0 {
		return fmt.Errorf("não existe registro com id %d em %q", id, tabela)
	}
	return nil
}

// Excluir apaga a linha com aquele id.
func (b *Banco) Excluir(tabela string, id int64) error {
	if err := validarNome(tabela); err != nil {
		return err
	}
	resultado, err := b.exec(fmt.Sprintf("DELETE FROM %s WHERE id = ?", tabela), id)
	if err != nil {
		return traduzirErro(err)
	}
	if n, _ := resultado.RowsAffected(); n == 0 {
		return fmt.Errorf("não existe registro com id %d em %q", id, tabela)
	}
	return nil
}

// Contar devolve quantas linhas a tabela tem.
func (b *Banco) Contar(tabela string) (int, error) {
	if err := validarNome(tabela); err != nil {
		return 0, err
	}
	var total int
	err := b.queryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", tabela)).Scan(&total)
	return total, err
}

// SQL roda uma consulta escrita à mão (SELECT) e devolve as linhas.
// Use "?" no lugar dos valores, NUNCA junte valores no texto (isso evita invasões).
//
//	acabando, err := db.SQL("SELECT * FROM produtos WHERE quantidade < ?", 5)
func (b *Banco) SQL(consulta string, valores ...any) ([]Dados, error) {
	linhas, err := b.query(consulta, valores...)
	if err != nil {
		return nil, traduzirErro(err)
	}
	defer linhas.Close()

	nomes, err := linhas.Columns()
	if err != nil {
		return nil, err
	}
	resultado := []Dados{}
	for linhas.Next() {
		celulas := make([]any, len(nomes))
		ponteiros := make([]any, len(nomes))
		for i := range celulas {
			ponteiros[i] = &celulas[i]
		}
		if err := linhas.Scan(ponteiros...); err != nil {
			return nil, err
		}
		linha := Dados{}
		for i, nome := range nomes {
			if bytes, ok := celulas[i].([]byte); ok {
				linha[nome] = string(bytes)
			} else {
				linha[nome] = celulas[i]
			}
		}
		resultado = append(resultado, linha)
	}
	return resultado, linhas.Err()
}

// Executar roda um comando escrito à mão (INSERT, UPDATE, DELETE, CREATE...).
// Devolve quantas linhas foram afetadas.
func (b *Banco) Executar(comando string, valores ...any) (int64, error) {
	resultado, err := b.exec(comando, valores...)
	if err != nil {
		return 0, traduzirErro(err)
	}
	return resultado.RowsAffected()
}

// ---------- Jeitos fáceis de ler os valores de uma linha ----------

// ID devolve o id da linha.
func (d Dados) ID() int64 { return d.Numero64("id") }

// Texto devolve o valor da coluna como texto ("" se estiver vazio).
func (d Dados) Texto(coluna string) string {
	switch v := d[coluna].(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case time.Time:
		return v.Format("02/01/2006 15:04")
	default:
		return fmt.Sprint(v)
	}
}

// Numero devolve o valor da coluna como número inteiro (0 se não der).
func (d Dados) Numero(coluna string) int { return int(d.Numero64(coluna)) }

// Numero64 é igual ao Numero, mas no tipo int64 (o tipo usado nos ids).
func (d Dados) Numero64(coluna string) int64 {
	switch v := d[coluna].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	case bool:
		if v {
			return 1
		}
		return 0
	default:
		n, _ := strconv.ParseInt(strings.TrimSpace(d.Texto(coluna)), 10, 64)
		return n
	}
}

// Decimal devolve o valor da coluna como número com vírgula (0 se não der).
func (d Dados) Decimal(coluna string) float64 {
	switch v := d[coluna].(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	case int:
		return float64(v)
	default:
		texto := strings.ReplaceAll(strings.TrimSpace(d.Texto(coluna)), ",", ".")
		n, _ := strconv.ParseFloat(texto, 64)
		return n
	}
}

// SimNao devolve o valor da coluna como verdadeiro/falso.
func (d Dados) SimNao(coluna string) bool { return d.Numero64(coluna) != 0 }

// ---------- Funções internas (não precisa mexer) ----------

var nomeValido = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// validarNome garante que nomes de tabelas e colunas são seguros
// (só letras sem acento, números e _). Isso protege contra SQL injection.
func validarNome(nome string) error {
	if !nomeValido.MatchString(nome) {
		return fmt.Errorf("banco: nome %q inválido (use só letras sem acento, números e _, sem espaços)", nome)
	}
	return nil
}

// separar transforma Dados em listas de colunas e valores, sempre na mesma ordem.
func separar(dados Dados) ([]string, []any, error) {
	colunas := make([]string, 0, len(dados))
	for c := range dados {
		if err := validarNome(c); err != nil {
			return nil, nil, err
		}
		colunas = append(colunas, c)
	}
	sort.Strings(colunas)
	valores := make([]any, len(colunas))
	for i, c := range colunas {
		valores[i] = dados[c]
	}
	return colunas, valores, nil
}

// traduzirErro deixa os erros mais comuns do SQLite em português.
func traduzirErro(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "UNIQUE constraint failed"):
		coluna := msg[strings.LastIndex(msg, ".")+1:]
		coluna = strings.TrimRight(coluna, ") ")
		return fmt.Errorf("já existe um registro com esse %s", coluna)
	case strings.Contains(msg, "NOT NULL constraint failed"):
		coluna := msg[strings.LastIndex(msg, ".")+1:]
		coluna = strings.TrimRight(coluna, ") ")
		return fmt.Errorf("o campo %s é obrigatório", coluna)
	case strings.Contains(msg, "no such table"):
		return fmt.Errorf("a tabela não existe (você chamou CriarTabela?): %v", err)
	case strings.Contains(msg, "has no column named") || strings.Contains(msg, "no such column"):
		return fmt.Errorf("coluna não existe na tabela: %v", err)
	}
	return err
}
