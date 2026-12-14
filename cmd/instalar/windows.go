//go:build windows

package main

// Instalação para todos os usuários no Windows. Usa só a biblioteca padrão do Go
// e programas que já vêm no Windows (reg.exe e net.exe), sem PowerShell.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const chaveAmbiente = `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Environment`

func nomeExe(nome string) string { return nome + ".exe" }

// pastaMaquina é onde tudo fica: C:\ProgramData\Go (bin\ e mod\).
// São as pastas do Go para todos os usuários; a vitrine é uma das moradoras.
func pastaMaquina() string { return filepath.Join(programData(), "Go") }

// pastaAntiga é onde as versões até a v0.1.3 instalavam. É migrada sozinha.
func pastaAntiga() string { return filepath.Join(programData(), "GoBibliotecas") }

func programData() string {
	if base := os.Getenv("ProgramData"); base != "" {
		return base
	}
	return `C:\ProgramData`
}

// removerTudo apaga uma pasta mesmo com arquivos "só leitura"
// (o Go deixa as bibliotecas baixadas assim, de propósito).
func removerTudo(pasta string) error {
	filepath.WalkDir(pasta, func(caminho string, d os.DirEntry, err error) error {
		if err == nil {
			if d.IsDir() {
				os.Chmod(caminho, 0o777)
			} else {
				os.Chmod(caminho, 0o666)
			}
		}
		return nil
	})
	return os.RemoveAll(pasta)
}

// ---------- Administrador ----------

// ehAdministrador: "net session" só funciona quando o programa roda como administrador.
func ehAdministrador() bool {
	return exec.Command("net", "session").Run() == nil
}

// comoAdministrador roda a tarefa direto, se já for administrador.
// Se não for, abre uma cópia deste instalador como administrador
// (o Windows mostra a janela "Deseja permitir...?") e espera ela terminar.
func comoAdministrador(o opcoes, tarefa func(opcoes) error) error {
	if o.elevado || ehAdministrador() {
		return tarefa(o)
	}
	eu, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{
		"--elevado",
		"--go", o.goExe,
		"--versao", o.versao,
		"--cache-usuario", o.cacheUser,
		"--bin-usuario", o.binUsuario,
	}
	if o.desinstalar {
		args = append(args, "--desinstalar")
	}
	if o.tudo {
		args = append(args, "--tudo")
	}
	fmt.Println("\nPara instalar para todos os usuários, o Windows vai pedir permissão de administrador.")
	fmt.Println("Aceite na janela que aparecer. A instalação continua numa janela nova; acompanhe por lá.")

	codigo, err := rodarComoAdministrador(eu, args)
	if err != nil {
		if errors.Is(err, syscall.Errno(1223)) { // ERROR_CANCELLED
			return fmt.Errorf("a permissão de administrador foi recusada. Para instalar só para você, use --usuario")
		}
		return err
	}
	if codigo != 0 {
		return fmt.Errorf("a janela de administrador terminou com erro (veja a mensagem que apareceu nela)")
	}
	if o.desinstalar {
		fmt.Println("\nPronto! A vitrine foi removida da máquina. Feche e abra o terminal.")
	} else {
		fmt.Println("\nPronto! A vitrine foi instalada para todos os usuários. Feche e abra o terminal e confira com:  vitrine versao")
	}
	return nil
}

// Estrutura SHELLEXECUTEINFOW da API do Windows.
type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     syscall.Handle
}

var (
	shell32         = syscall.NewLazyDLL("shell32.dll")
	shellExecuteExW = shell32.NewProc("ShellExecuteExW")
	user32          = syscall.NewLazyDLL("user32.dll")
	sendMessageTO   = user32.NewProc("SendMessageTimeoutW")
)

// rodarComoAdministrador abre o programa com o verbo "runas" (pede o administrador)
// e espera ele terminar, devolvendo o código de saída.
func rodarComoAdministrador(programa string, args []string) (uint32, error) {
	var partes []string
	for _, a := range args {
		partes = append(partes, syscall.EscapeArg(a))
	}
	verbo, _ := syscall.UTF16PtrFromString("runas")
	arquivo, _ := syscall.UTF16PtrFromString(programa)
	parametros, _ := syscall.UTF16PtrFromString(strings.Join(partes, " "))
	pasta, _ := os.Getwd()
	dir, _ := syscall.UTF16PtrFromString(pasta)

	info := shellExecuteInfo{
		fMask:        0x00000040, // SEE_MASK_NOCLOSEPROCESS: queremos esperar o processo
		lpVerb:       verbo,
		lpFile:       arquivo,
		lpParameters: parametros,
		lpDirectory:  dir,
		nShow:        1, // SW_SHOWNORMAL
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	ok, _, errChamada := shellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return 0, errChamada
	}
	defer syscall.CloseHandle(info.hProcess)
	if _, err := syscall.WaitForSingleObject(info.hProcess, syscall.INFINITE); err != nil {
		return 0, err
	}
	var codigo uint32
	if err := syscall.GetExitCodeProcess(info.hProcess, &codigo); err != nil {
		return 0, err
	}
	return codigo, nil
}

// ---------- Instalar para a máquina ----------

func instalarMaquina(o opcoes) error {
	base := pastaMaquina()
	bin := filepath.Join(base, "bin")
	mod := filepath.Join(base, "mod")
	fmt.Printf("\nInstalando a vitrine %s para todos os usuários em %s\n\n", o.versao, base)

	for _, p := range []string{bin, mod} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			return fmt.Errorf("não consegui criar %s: %w", p, err)
		}
	}

	// 1. Instala a vitrine e baixa TODAS as dependências para a pasta da máquina.
	//    Reaproveita o que já foi baixado pelo usuário, se tiver, antes de ir à internet.
	proxy := "https://proxy.golang.org,direct"
	if o.cacheUser != "" {
		proxy = "file:///" + filepath.ToSlash(filepath.Join(o.cacheUser, "cache", "download")) + "," + proxy
	}
	env := ambiente(map[string]string{"GOBIN": bin, "GOMODCACHE": mod, "GOPROXY": proxy})
	fmt.Println("[1/5] Baixando e compilando a vitrine e as dependências...")
	if err := goInstall(o.goExe, o.versao, env); err != nil {
		return err
	}

	// 2. Variáveis da máquina: todo usuário passa a usar essa pasta.
	fmt.Println("[2/5] Configurando as variáveis de ambiente da máquina (GOBIN e GOMODCACHE)...")
	if err := regGravar("GOBIN", "REG_SZ", bin); err != nil {
		return err
	}
	if err := regGravar("GOMODCACHE", "REG_SZ", mod); err != nil {
		return err
	}

	// 3. PATH da máquina: para o comando "vitrine" funcionar em qualquer terminal.
	fmt.Println("[3/5] Colocando a pasta bin no PATH da máquina...")
	if err := pathAdicionar(bin); err != nil {
		return err
	}
	avisarWindows()

	// 4. Migra a instalação antiga (C:\ProgramData\GoBibliotecas), se existir.
	fmt.Println("[4/5] Removendo a instalação antiga (GoBibliotecas), se existir...")
	if antiga := pastaAntiga(); existe(antiga) {
		if err := removerTudo(antiga); err != nil {
			fmt.Printf("      Aviso: não consegui apagar %s por completo (%v). Pode apagar à mão depois.\n", antiga, err)
		}
		pathRemover(filepath.Join(antiga, "bin"))
		avisarWindows()
	}

	// 5. Remove a cópia antiga do usuário (se existir), para não ficar duplicado.
	fmt.Println("[5/5] Removendo cópia antiga só do usuário, se existir...")
	if o.binUsuario != "" {
		antigo := filepath.Join(o.binUsuario, "vitrine.exe")
		for i := 0; i < 5; i++ {
			if err := os.Remove(antigo); err == nil || os.IsNotExist(err) {
				break
			}
			time.Sleep(time.Second)
		}
	}

	fmt.Printf(`
Pronto! A vitrine %s está instalada para todos os usuários.

  Pasta do Go para todos os usuários:  %s
    bin\   o comando vitrine.exe (e outros comandos Go que forem instalados)
    mod\   a vitrine, o SQLite e as dependências (e outras bibliotecas Go)

  Variáveis da máquina:  GOBIN=%s
                         GOMODCACHE=%s
  PATH da máquina:       %s adicionado

Feche e abra o terminal e confira com:  vitrine versao
`, o.versao, base, bin, mod, bin)
	return nil
}

// ---------- Desinstalar da máquina ----------

// desinstalarMaquina remove só a vitrine (o comando e a biblioteca).
// Com --tudo, remove a pasta C:\ProgramData\Go inteira e as variáveis.
func desinstalarMaquina(o opcoes) error {
	base := pastaMaquina()
	bin := filepath.Join(base, "bin")
	mod := filepath.Join(base, "mod")

	if o.tudo {
		fmt.Printf("\nRemovendo TUDO da pasta do Go para todos os usuários (%s)...\n\n", base)
		for _, pasta := range []string{base, pastaAntiga()} {
			if existe(pasta) {
				if err := removerTudo(pasta); err != nil {
					return fmt.Errorf("não consegui apagar %s (algum programa Go está rodando? feche-o e tente de novo): %w", pasta, err)
				}
			}
		}
		regApagar("GOBIN")
		regApagar("GOMODCACHE")
		pathRemover(bin)
		pathRemover(filepath.Join(pastaAntiga(), "bin"))
		avisarWindows()
		fmt.Printf("Pronto! Removidos: a pasta %s, as variáveis GOBIN e GOMODCACHE da máquina e a entrada no PATH.\n", base)
		return nil
	}

	fmt.Println("\nRemovendo a vitrine da máquina...")
	exe := filepath.Join(bin, "vitrine.exe")
	if err := os.Remove(exe); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("não consegui apagar %s (a vitrine está rodando? feche-a e tente de novo): %w", exe, err)
	}
	// O Go guarda o nome com "!" antes das letras maiúsculas: RichardLhamas99 -> !richard!lhamas99
	dono := filepath.Join("github.com", "!richard!lhamas99")
	for _, pasta := range []string{
		filepath.Join(mod, dono),
		filepath.Join(mod, "cache", "download", dono),
	} {
		if err := removerTudo(pasta); err != nil {
			return fmt.Errorf("não consegui apagar %s: %w", pasta, err)
		}
	}
	fmt.Printf(`
Pronto! A vitrine foi removida:
  - o comando %s
  - a biblioteca em %s

Ficaram as outras bibliotecas (como o SQLite), que outros projetos Go podem usar,
e as configurações do Go para todos os usuários (GOBIN, GOMODCACHE e PATH).
Para remover tudo isso também:  ... cmd/instalar@latest --desinstalar --tudo
`, exe, filepath.Join(mod, dono))
	return nil
}

func existe(caminho string) bool {
	_, err := os.Stat(caminho)
	return err == nil
}

// ---------- Registro do Windows (via reg.exe, que já vem no Windows) ----------

func regGravar(nome, tipo, valor string) error {
	saida, err := exec.Command("reg", "add", chaveAmbiente, "/v", nome, "/t", tipo, "/d", valor, "/f").CombinedOutput()
	if err != nil {
		return fmt.Errorf("não consegui gravar a variável %s: %s", nome, strings.TrimSpace(string(saida)))
	}
	return nil
}

func regLer(nome string) (string, error) {
	saida, err := exec.Command("reg", "query", chaveAmbiente, "/v", nome).Output()
	if err != nil {
		return "", err
	}
	for _, linha := range strings.Split(string(saida), "\n") {
		campos := strings.Fields(linha)
		if len(campos) >= 2 && strings.EqualFold(campos[0], nome) {
			for _, tipo := range []string{"REG_EXPAND_SZ", "REG_SZ"} {
				if _, valor, ok := strings.Cut(linha, tipo); ok {
					return strings.TrimSpace(valor), nil
				}
			}
		}
	}
	return "", fmt.Errorf("variável %s não encontrada", nome)
}

func regApagar(nome string) {
	exec.Command("reg", "delete", chaveAmbiente, "/v", nome, "/f").Run()
}

func pathAdicionar(pasta string) error {
	atual, err := regLer("Path")
	if err != nil {
		return fmt.Errorf("não consegui ler o PATH da máquina: %w", err)
	}
	for _, item := range strings.Split(atual, ";") {
		if strings.EqualFold(strings.TrimRight(item, `\`), strings.TrimRight(pasta, `\`)) {
			return nil // já está lá
		}
	}
	novo := strings.TrimRight(atual, ";") + ";" + pasta
	return regGravar("Path", "REG_EXPAND_SZ", novo)
}

func pathRemover(pasta string) error {
	atual, err := regLer("Path")
	if err != nil {
		return nil
	}
	var fica []string
	for _, item := range strings.Split(atual, ";") {
		if item != "" && !strings.EqualFold(strings.TrimRight(item, `\`), strings.TrimRight(pasta, `\`)) {
			fica = append(fica, item)
		}
	}
	novo := strings.Join(fica, ";")
	if novo == atual {
		return nil
	}
	return regGravar("Path", "REG_EXPAND_SZ", novo)
}

// avisarWindows conta para os programas abertos que as variáveis mudaram.
func avisarWindows() {
	ambiente, _ := syscall.UTF16PtrFromString("Environment")
	var resultado uintptr
	sendMessageTO.Call(
		0xFFFF, // HWND_BROADCAST
		0x001A, // WM_SETTINGCHANGE
		0,
		uintptr(unsafe.Pointer(ambiente)),
		0x0002, // SMTO_ABORTIFHUNG
		5000,
		uintptr(unsafe.Pointer(&resultado)),
	)
}
