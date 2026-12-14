package banco

// Este arquivo é o "raio-X" do banco: mostra o SQL que a biblioteca roda,
// o código que cria as tabelas e um diagrama das tabelas e suas ligações.

import (
	"database/sql"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ComandoSQL é um comando que a biblioteca rodou no banco por você.
type ComandoSQL struct {
	Quando  time.Time
	SQL     string
	Valores []any
	Erro    string
}

// historico guarda os últimos comandos (é seguro usar de várias goroutines ao mesmo tempo).
type historico struct {
	mu       sync.Mutex
	comandos []ComandoSQL
}

const maxHistorico = 100

func (h *historico) anotar(c ComandoSQL) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.comandos = append(h.comandos, c)
	if len(h.comandos) > maxHistorico {
		h.comandos = h.comandos[len(h.comandos)-maxHistorico:]
	}
}

// MostrarSQL liga (true) ou desliga (false) a impressão de todo SQL no terminal.
// Ótimo para aprender: você vê o SQL de verdade por trás de cada Inserir, Listar...
func (b *Banco) MostrarSQL(ligar bool) { b.mostrar = ligar }

// UltimosComandos devolve os últimos comandos SQL rodados, do mais novo para o mais antigo.
func (b *Banco) UltimosComandos(quantos int) []ComandoSQL {
	b.historico.mu.Lock()
	defer b.historico.mu.Unlock()
	total := len(b.historico.comandos)
	if quantos <= 0 || quantos > total {
		quantos = total
	}
	lista := make([]ComandoSQL, 0, quantos)
	for i := total - 1; i >= total-quantos; i-- {
		lista = append(lista, b.historico.comandos[i])
	}
	return lista
}

// Texto devolve o comando como texto legível, com os valores no lugar dos "?".
// Senhas e tokens aparecem como ••••.
func (c ComandoSQL) Texto() string {
	texto := c.SQL
	for _, v := range c.Valores {
		var mostrado string
		switch x := v.(type) {
		case string:
			if parecePrivado(x) {
				mostrado = "'••••'"
			} else {
				mostrado = "'" + strings.ReplaceAll(x, "'", "''") + "'"
			}
		case nil:
			mostrado = "NULL"
		default:
			mostrado = fmt.Sprint(x)
		}
		texto = strings.Replace(texto, "?", mostrado, 1)
	}
	return texto
}

func parecePrivado(s string) bool {
	return strings.HasPrefix(s, "pbkdf2$") || (len(s) == 64 && padraoHex.MatchString(s))
}

// ---------- Estrutura do banco ----------

// Coluna descreve uma coluna de uma tabela.
type Coluna struct {
	Nome        string
	Tipo        string
	Obrigatoria bool
	ChavePrim   bool
	Referencia  string // nome da tabela ligada (REF), ou ""
}

// Tabelas devolve o nome de todas as tabelas do banco.
func (b *Banco) Tabelas() ([]string, error) {
	linhas, err := b.conexao.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer linhas.Close()
	var nomes []string
	for linhas.Next() {
		var n string
		if err := linhas.Scan(&n); err != nil {
			return nil, err
		}
		nomes = append(nomes, n)
	}
	return nomes, linhas.Err()
}

// Colunas devolve as colunas de uma tabela, incluindo as ligações (REF).
func (b *Banco) Colunas(tabela string) ([]Coluna, error) {
	if err := validarNome(tabela); err != nil {
		return nil, err
	}
	refs := map[string]string{}
	fk, err := b.conexao.Query(fmt.Sprintf("PRAGMA foreign_key_list(%s)", tabela))
	if err == nil {
		cols, _ := fk.Columns()
		for fk.Next() {
			valores := make([]any, len(cols))
			ponteiros := make([]any, len(cols))
			for i := range valores {
				ponteiros[i] = &valores[i]
			}
			if fk.Scan(ponteiros...) == nil {
				linha := map[string]string{}
				for i, c := range cols {
					linha[c] = textoDe(valores[i])
				}
				refs[linha["from"]] = linha["table"]
			}
		}
		fk.Close()
	}

	info, err := b.conexao.Query(fmt.Sprintf("PRAGMA table_info(%s)", tabela))
	if err != nil {
		return nil, err
	}
	defer info.Close()
	var colunas []Coluna
	for info.Next() {
		var (
			cid         int
			nome, tipo  string
			notnull, pk int
			padrao      sql.NullString
		)
		if err := info.Scan(&cid, &nome, &tipo, &notnull, &padrao, &pk); err != nil {
			return nil, err
		}
		colunas = append(colunas, Coluna{
			Nome: nome, Tipo: tipo, Obrigatoria: notnull == 1, ChavePrim: pk > 0, Referencia: refs[nome],
		})
	}
	return colunas, info.Err()
}

// CodigoSQL devolve o código SQL que cria todas as tabelas (o "esquema" do banco).
func (b *Banco) CodigoSQL() (string, error) {
	linhas, err := b.conexao.Query("SELECT sql FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND sql IS NOT NULL ORDER BY name")
	if err != nil {
		return "", err
	}
	defer linhas.Close()
	var partes []string
	for linhas.Next() {
		var s string
		if err := linhas.Scan(&s); err != nil {
			return "", err
		}
		partes = append(partes, s+";")
	}
	return strings.Join(partes, "\n\n"), linhas.Err()
}

// ---------- Funções internas que anotam cada comando ----------

func (b *Banco) anotar(comando string, valores []any, err error) {
	c := ComandoSQL{Quando: time.Now(), SQL: comando, Valores: valores}
	if err != nil {
		c.Erro = err.Error()
	}
	b.historico.anotar(c)
	if b.mostrar {
		if err != nil {
			log.Printf("SQL  %s   [erro: %v]", c.Texto(), err)
		} else {
			log.Printf("SQL  %s", c.Texto())
		}
	}
}

func (b *Banco) exec(comando string, valores ...any) (sql.Result, error) {
	r, err := b.conexao.Exec(comando, valores...)
	b.anotar(comando, valores, err)
	return r, err
}

func (b *Banco) query(comando string, valores ...any) (*sql.Rows, error) {
	r, err := b.conexao.Query(comando, valores...)
	b.anotar(comando, valores, err)
	return r, err
}

func (b *Banco) queryRow(comando string, valores ...any) *sql.Row {
	b.anotar(comando, valores, nil)
	return b.conexao.QueryRow(comando, valores...)
}

var padraoHex = regexp.MustCompile(`^[0-9a-f]+$`)

var padraoRef = regexp.MustCompile(`(?i)^REF\(([^)]+)\)$`)

func referencia(m string) (string, bool) {
	partes := padraoRef.FindStringSubmatch(m)
	if partes == nil {
		return "", false
	}
	return partes[1], true
}

func textoDe(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}

// Silencioso devolve uma cópia do banco que NÃO anota os comandos no histórico.
// A biblioteca usa isso para consultas internas repetitivas (ex: conferir o login a cada página).
func (b *Banco) Silencioso() *Banco {
	return &Banco{conexao: b.conexao, historico: &historico{}}
}
