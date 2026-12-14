package banco

// Este arquivo desenha o diagrama das tabelas em SVG (um formato de imagem
// que é só texto). Funciona sem internet e dá pra salvar como arquivo.

import (
	"fmt"
	"html"
	"os"
	"strings"
)

// Medidas do desenho (em pixels)
const (
	larguraCaixa  = 250
	alturaTopo    = 34
	alturaLinha   = 24
	espacoColunas = 110
	espacoLinhas  = 36
	margem        = 24
)

type caixa struct {
	nome    string
	colunas []Coluna
	nivel   int
	x, y    int
	altura  int
}

// Diagrama devolve o desenho das tabelas e das ligações entre elas, em SVG.
// As tabelas "mães" ficam à esquerda e as que apontam pra elas (REF) à direita.
func (b *Banco) Diagrama() (string, error) {
	nomes, err := b.Tabelas()
	if err != nil {
		return "", err
	}
	if len(nomes) == 0 {
		return `<svg xmlns="http://www.w3.org/2000/svg" width="300" height="40"><text x="10" y="25" font-family="sans-serif" font-size="14">Nenhuma tabela ainda.</text></svg>`, nil
	}

	caixas := map[string]*caixa{}
	for _, n := range nomes {
		cols, err := b.Colunas(n)
		if err != nil {
			return "", err
		}
		caixas[n] = &caixa{nome: n, colunas: cols, nivel: -1, altura: alturaTopo + len(cols)*alturaLinha + 8}
	}

	// Nível de cada tabela: 0 se não aponta pra ninguém; senão, 1 + nível da mãe.
	var calcular func(c *caixa, visitando map[string]bool) int
	calcular = func(c *caixa, visitando map[string]bool) int {
		if c.nivel >= 0 {
			return c.nivel
		}
		if visitando[c.nome] {
			return 0 // ligação circular: não entra em loop
		}
		visitando[c.nome] = true
		nivel := 0
		for _, col := range c.colunas {
			if mae, ok := caixas[col.Referencia]; ok && mae != c {
				if n := calcular(mae, visitando) + 1; n > nivel {
					nivel = n
				}
			}
		}
		c.nivel = nivel
		return nivel
	}
	maxNivel := 0
	for _, n := range nomes {
		if nv := calcular(caixas[n], map[string]bool{}); nv > maxNivel {
			maxNivel = nv
		}
	}

	// Posiciona as caixas: uma coluna por nível, empilhadas.
	alturaColuna := make([]int, maxNivel+1)
	for _, n := range nomes {
		c := caixas[n]
		c.x = margem + c.nivel*(larguraCaixa+espacoColunas)
		c.y = margem + alturaColuna[c.nivel]
		alturaColuna[c.nivel] += c.altura + espacoLinhas
	}
	alturaTotal := 0
	for _, a := range alturaColuna {
		if a > alturaTotal {
			alturaTotal = a
		}
	}
	largura := margem*2 + (maxNivel+1)*larguraCaixa + maxNivel*espacoColunas
	altura := alturaTotal - espacoLinhas + margem*2

	var s strings.Builder
	fmt.Fprintf(&s, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" font-family="Bahnschrift, 'DIN Alternate', 'Roboto Condensed', 'Arial Narrow', sans-serif" font-size="13" role="img" aria-label="Diagrama das tabelas do banco">`,
		largura, altura, largura, altura)
	s.WriteString(`<defs><marker id="muitos" viewBox="0 0 12 12" refX="11" refY="6" markerWidth="12" markerHeight="12" orient="auto"><path d="M11 0 L1 6 L11 12 M1 0 V12" fill="none" stroke="#2340A0" stroke-width="1.4"/></marker>` +
		`<marker id="um" viewBox="0 0 12 12" refX="1" refY="6" markerWidth="12" markerHeight="12" orient="auto"><path d="M4 0 V12 M8 0 V12" fill="none" stroke="#2340A0" stroke-width="1.4"/></marker></defs>`)

	// Ligações primeiro, para ficarem por baixo das caixas.
	ligacao := 0
	for _, n := range nomes {
		filha := caixas[n]
		for i, col := range filha.colunas {
			mae, ok := caixas[col.Referencia]
			if !ok {
				continue
			}
			y2 := filha.y + alturaTopo + i*alturaLinha + alturaLinha/2
			idx := 0
			for k, mc := range mae.colunas {
				if mc.ChavePrim {
					idx = k
				}
			}
			y1 := mae.y + alturaTopo + idx*alturaLinha + alturaLinha/2
			var caminho string
			if mae.x < filha.x {
				x1 := mae.x + larguraCaixa
				x2 := filha.x
				meio := x1 + espacoColunas/2 + (ligacao%4-2)*8
				caminho = fmt.Sprintf("M%d %d H%d V%d H%d", x1, y1, meio, y2, x2)
			} else { // mesma coluna (ex: tabela que aponta pra ela mesma)
				x := mae.x + larguraCaixa
				fora := x + 30 + ligacao%4*8
				caminho = fmt.Sprintf("M%d %d H%d V%d H%d", x, y1, fora, y2, x)
			}
			fmt.Fprintf(&s, `<path d="%s" fill="none" stroke="#2340A0" stroke-width="1.4" marker-start="url(#um)" marker-end="url(#muitos)"/>`, caminho)
			ligacao++
		}
	}

	// Caixas das tabelas
	for _, n := range nomes {
		c := caixas[n]
		fmt.Fprintf(&s, `<g><rect x="%d" y="%d" width="%d" height="%d" rx="3" fill="#FBFCFA" stroke="#1F2A2B" stroke-width="1.5"/>`, c.x, c.y, larguraCaixa, c.altura)
		fmt.Fprintf(&s, `<path d="M%d %d h%d" stroke="#1F2A2B" stroke-width="1.5"/>`, c.x, c.y+alturaTopo, larguraCaixa)
		fmt.Fprintf(&s, `<text x="%d" y="%d" font-size="15" font-weight="700" fill="#1F2A2B">%s</text>`, c.x+12, c.y+22, html.EscapeString(c.nome))
		for i, col := range c.colunas {
			y := c.y + alturaTopo + i*alturaLinha + 17
			cor := "#1F2A2B"
			if col.ChavePrim || col.Referencia != "" {
				cor = "#2340A0"
			}
			fmt.Fprintf(&s, `<text x="%d" y="%d" fill="%s">%s</text>`, c.x+12, y, cor, html.EscapeString(col.Nome))
			marca := map[string]string{"TEXT": "texto", "INTEGER": "número", "REAL": "decimal"}[strings.ToUpper(col.Tipo)]
			if marca == "" {
				marca = strings.ToLower(col.Tipo)
			}
			switch {
			case col.ChavePrim:
				marca = "chave"
			case col.Referencia != "":
				marca = "ref " + col.Referencia
			}
			fmt.Fprintf(&s, `<text x="%d" y="%d" text-anchor="end" fill="#6A7470" font-size="12">%s</text>`, c.x+larguraCaixa-12, y, html.EscapeString(marca))
		}
		s.WriteString(`</g>`)
	}
	s.WriteString(`</svg>`)
	return s.String(), nil
}

// SalvarDiagrama salva o diagrama num arquivo .svg, que abre em qualquer navegador
// e dá pra colocar em apresentações e documentos.
//
//	db.SalvarDiagrama("diagrama.svg")
func (b *Banco) SalvarDiagrama(arquivo string) error {
	svg, err := b.Diagrama()
	if err != nil {
		return err
	}
	return os.WriteFile(arquivo, []byte(svg), 0o644)
}
