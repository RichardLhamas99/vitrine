// Pacote vitrine guarda uma cópia do próprio código da biblioteca dentro do
// programa "vitrine" (o comando). É assim que "vitrine novo" consegue criar
// projetos sem internet e sem GitHub.
package vitrine

import "embed"

// Versao da biblioteca.
const Versao = "0.1.4"

// Modulo é o endereço da biblioteca (o nome usado nos import).
const Modulo = "github.com/RichardLhamas99/vitrine"

// Arquivos são os arquivos da biblioteca e do exemplo, embutidos no programa.
// O go.mod e o go.sum vão junto: eles travam a versão de cada dependência,
// para todo projeto novo usar exatamente as versões já testadas.
//
//go:embed banco/*.go tela/*.go exemplos/estoque/main.go README.md go.mod go.sum
var Arquivos embed.FS
