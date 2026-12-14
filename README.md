# vitrine

Telas web, banco de dados e login em Go, escrevendo só Go.
Você escreve **só Go**. A vitrine cuida do HTML, do visual e do SQL.

```go
app := tela.NovoApp("Meu Sistema")
app.Pagina("/", "Início", func(p *tela.Pagina) {
    p.Titulo("Olá!")
    nome := p.Campo("Seu nome")
    if p.Botao("Enviar") {
        p.Sucesso("Oi, " + nome + "!")
    }
})
app.Rodar(":8080")
```

---

## 1. Instalar (uma vez por computador)

Instale o Go (versão 1.26 ou mais nova) em **go.dev/dl**. Depois, no terminal, **um comando só**:

```bash
go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest
```

Por padrão, isso instala a vitrine **para todos os usuários do computador**
(o Windows pede permissão de administrador) e baixa **todas as dependências** (o SQLite e as peças dele),
com as versões travadas no `go.sum`. Depois disso, criar e rodar projetos funciona **sem internet**.

No Windows, tudo fica na pasta do Go para todos os usuários:

```
C:\ProgramData\Go\
├── bin\    o comando vitrine.exe
└── mod\    a biblioteca, o SQLite e as dependências
```

Essas são as pastas do Go da máquina (`GOBIN` e `GOMODCACHE`): outras bibliotecas e comandos Go
que você usar também vão morar ali. A vitrine é uma das moradoras.

Feche e abra o terminal de novo e confira com `vitrine versao`.

| Quero... | Comando |
|---|---|
| Instalar para todos os usuários (padrão) | `go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest` |
| Instalar só para mim (sem administrador) | `go run github.com/RichardLhamas99/vitrine/cmd/instalar@latest --usuario` |
| Atualizar | o mesmo comando de instalar, de novo |
| Desinstalar só a vitrine | o mesmo comando, com `--desinstalar` (e `--usuario`, se instalou só para você) |
| Desinstalar tudo, incluindo a pasta `C:\ProgramData\Go` | o mesmo comando, com `--desinstalar --tudo` |

(O jeito tradicional do Go também funciona, só para o seu usuário:
`go install github.com/RichardLhamas99/vitrine/cmd/vitrine@latest`.)

---

## 2. Usar

```bash
vitrine novo loja      # cria a pasta "loja" com um projeto pronto
cd loja
vitrine rodar          # compila, liga o sistema e abre o navegador
```

Edite o `app.go`, salve, aperte **Ctrl+C** no terminal e rode `vitrine rodar` de novo.

O `vitrine rodar` compila o projeto sempre no mesmo lugar: **`bin\loja.exe`**. Esse arquivo é o seu sistema
pronto: dá pra copiar para outro computador Windows e rodar **sem precisar do Go**.
Para só gerar o `.exe`, sem rodar: `vitrine compilar`.

Quer ver um sistema completo, com login e estoque?

```bash
vitrine exemplo estoque
cd estoque
vitrine rodar
```

Cada projeto leva uma cópia da biblioteca na subpasta `vitrine/`. O banco de dados é o arquivo `.db`
dentro do projeto: apagou, começou do zero. O `bin\` e o `.db` já ficam de fora do Git (`.gitignore`).

### Só no seu computador, ou na rede?

Por padrão, o sistema abre **só no seu computador**: ninguém da rede acessa e o Firewall do Windows nem pergunta.
Para abrir em outros computadores e celulares no mesmo Wi-Fi, troque `app.Rodar` por `app.RodarNaRede`:

```go
app.RodarNaRede(":8080")   // o terminal mostra o endereço para acessar de fora
```

---

## 3. Cola rápida: `banco`

| O que fazer | Código |
|---|---|
| Abrir/criar o banco | `db := banco.Abrir("dados.db")` |
| Ver o SQL no terminal | `db.MostrarSQL(true)` |
| Criar tabela | `db.CriarTabela("produtos", "nome TEXTO OBRIGATORIO", "qtd NUMERO", "preco DINHEIRO")` |
| Ligar tabelas | `"produto_id NUMERO REF(produtos)"` |
| Inserir | `id, err := db.Inserir("produtos", banco.Dados{"nome": "Caneta", "qtd": 10})` |
| Listar tudo | `lista, err := db.Listar("produtos")` |
| Buscar igual | `lista, err := db.Buscar("produtos", "categoria", "Limpeza")` |
| Pesquisar parecido | `lista, err := db.Pesquisar("produtos", "nome", "cane")` |
| Buscar um | `p, achou, err := db.BuscarUm("produtos", "nome", "Caneta")` |
| Buscar por id | `p, achou, err := db.BuscarPorID("produtos", 3)` |
| Atualizar | `err := db.Atualizar("produtos", 3, banco.Dados{"qtd": 25})` |
| Excluir | `err := db.Excluir("produtos", 3)` |
| Contar | `total, err := db.Contar("produtos")` |
| SQL na mão | `lista, err := db.SQL("SELECT * FROM produtos WHERE qtd < ?", 5)` |
| Ler um valor | `p.Texto("nome")`, `p.Numero("qtd")`, `p.Decimal("preco")`, `p.ID()` |
| Código SQL das tabelas | `codigo, err := db.CodigoSQL()` |
| Diagrama (SVG, sem internet) | `svg, err := db.Diagrama()` |
| Salvar diagrama em arquivo | `db.SalvarDiagrama("diagrama.svg")` |

**Tipos:** `TEXTO`, `NUMERO`, `DECIMAL`, `DINHEIRO`, `DATA`, `SIMNAO`.
**Modificadores:** `OBRIGATORIO`, `UNICO`, `REF(outra_tabela)`.
Toda tabela ganha `id` e `criado_em` sozinha.

---

## 4. Cola rápida: `tela`

| O que fazer | Código |
|---|---|
| Criar o sistema | `app := tela.NovoApp("Nome")` |
| Página aberta | `app.Pagina("/caminho", "Título no menu", func(p *tela.Pagina) { ... })` |
| Página só com login | `app.PaginaProtegida(...)` |
| Ativar login e cadastro | `app.AtivarLogin(db)` |
| Página pronta do banco | `app.PaginaDoBanco(db)` (diagrama + SQL + histórico) |
| Ligar (só no seu computador) | `app.Rodar(":8080")` |
| Ligar para a rede toda | `app.RodarNaRede(":8080")` |

Dentro da página (`p`):

| Mostrar | Perguntar | Agir |
|---|---|---|
| `p.Titulo("...")` | `p.Campo("Nome")` → texto | `p.Botao("Salvar")` → true se clicou |
| `p.Subtitulo("...")` | `p.CampoNumero("Qtd")` → int | `p.TabelaComBotao(lista, "Excluir", ...)` → id clicado |
| `p.Texto("...")` | `p.CampoDecimal("Preço")` → float64 | `p.Recarregar()` → recomeça a página limpa |
| `p.Sucesso / Erro / Aviso / Info` | `p.CampoEmail`, `p.CampoSenha` | `p.IrPara("/outra")` |
| `p.Metrica("Total", 42)` | `p.AreaTexto("Obs")` | `p.Usuario()` → quem está logado |
| `p.Tabela(lista, "nome:Produto", "qtd:Qtd")` | `p.Selecao("Cor", "Azul", "Verde")` | |
| `p.Codigo("...")` | `p.Marcar("Ativo?")` → bool | |
| `p.CodigoSQLDoBanco(db)`, `p.DiagramaDoBanco(db)`, `p.HistoricoSQL(db, 20)` | | |
| `tela.Dinheiro(12.5)` → "R$ 12,50" | | |

### Como a vitrine pensa

A sua função de página **roda de novo a cada clique**, de cima pra baixo.
Por isso `p.Campo` devolve o que foi digitado e `p.Botao` devolve `true` na vez em que foi clicado.
Depois de salvar ou excluir, chame `p.Recarregar()`: a página recomeça limpa e a mensagem de sucesso continua aparecendo.

---

## 5. O que já vem de segurança

- Senhas guardadas com **PBKDF2-SHA256** (embaralhadas, impossível ler de volta).
- Login dura 7 dias, com cookie protegido (`HttpOnly`, `SameSite`).
- Todo valor vai pro banco com `?` (protege contra SQL injection).
- Todo texto na tela é "escapado" (protege contra HTML/JS malicioso).
- No histórico de SQL, senhas e tokens aparecem como `••••`.

**Antes de colocar na internet de verdade:** use HTTPS (atrás de um Caddy ou Nginx, por exemplo) e pense em limitar tentativas de login.

---

## 6. Por dentro (pra estudar depois)

| Arquivo | O que faz |
|---|---|
| `banco/banco.go` | Abrir, CriarTabela, Inserir, Listar, Buscar, Atualizar, Excluir |
| `banco/raio_x.go` | Histórico de SQL, código das tabelas, diagrama |
| `tela/app.go` | Servidor, menu, páginas, Recarregar |
| `tela/pagina.go` | Campos, botões, tabelas, mensagens |
| `tela/desenho.go` | Transforma tudo em HTML + o visual (CSS) |
| `tela/login.go` | Cadastro, login, sessão e senhas |
| `banco/diagrama.go` | Desenha o diagrama das tabelas em SVG |
| `cmd/vitrine/main.go` | O comando `vitrine` (novo, exemplo, rodar, compilar) |
| `cmd/instalar/` | O instalador (para todos os usuários ou só para você) |
| `arquivos.go` | Embute a biblioteca dentro do comando |
