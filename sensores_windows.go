package main

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel = windows.NewLazySystemDLL("kernel32.dll")
	pdh    = windows.NewLazySystemDLL("pdh.dll")
	bth    = windows.NewLazySystemDLL("bthprops.cpl")

	pSystemTimes = kernel.NewProc("GetSystemTimes")
	pMemoria     = kernel.NewProc("GlobalMemoryStatusEx")
	pEnergia     = kernel.NewProc("GetSystemPowerStatus")
)

type medidorCPU struct{ ocioso, total uint64 }

func (m *medidorCPU) Le() int {
	var i, k, u windows.Filetime
	if r, _, _ := pSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u))); r == 0 {
		return -1
	}
	n := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	oc, tot := n(i), n(k)+n(u) // o tempo de kernel já inclui o ocioso
	do, dt := oc-m.ocioso, tot-m.total
	primeira := m.total == 0
	m.ocioso, m.total = oc, tot
	if primeira || dt == 0 || do > dt {
		return -1
	}
	return int((dt - do) * 100 / dt)
}

func memoria() int {
	var m struct {
		tam, uso uint32
		_        [7]uint64
	}
	m.tam = uint32(unsafe.Sizeof(m))
	if r, _, _ := pMemoria.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return -1
	}
	return int(m.uso)
}

func bateria() (pct int, tomada, carregando bool) {
	var s struct {
		ac, flag, pct, econ byte
		_                   [2]uint32
	}
	if r, _, _ := pEnergia.Call(uintptr(unsafe.Pointer(&s))); r == 0 || s.pct > 100 {
		return -1, true, false
	}
	return int(s.pct), s.ac == 1, s.flag&8 != 0 && s.flag != 255
}

// medidorGPU soma o uso do motor 3D de todos os programas.
type medidorGPU struct{ consulta, contador uintptr }

func novaGPU() *medidorGPU {
	g := &medidorGPU{}
	if pdh.Load() != nil {
		return g
	}
	if r, _, _ := pdh.NewProc("PdhOpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&g.consulta))); r != 0 {
		return &medidorGPU{}
	}
	c, _ := windows.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
	if r, _, _ := pdh.NewProc("PdhAddEnglishCounterW").Call(g.consulta, uintptr(unsafe.Pointer(c)), 0, uintptr(unsafe.Pointer(&g.contador))); r != 0 {
		return &medidorGPU{}
	}
	pdh.NewProc("PdhCollectQueryData").Call(g.consulta)
	return g
}

func (g *medidorGPU) Le() int {
	if g.contador == 0 {
		return -1
	}
	if r, _, _ := pdh.NewProc("PdhCollectQueryData").Call(g.consulta); r != 0 {
		return -1
	}
	soma := 0.0
	for _, i := range contadores(g.contador) {
		if strings.HasSuffix(i.nome, "engtype_3D") {
			soma += i.valor
		}
	}
	return min(int(soma+0.5), 100)
}

type contador struct {
	nome  string
	valor float64
}

// contadores lê todas as instâncias de um contador do Windows já coletado.
func contadores(c uintptr) (r []contador) {
	type item struct {
		nome   *uint16
		status uint32
		valor  float64
	}
	const formato = 0x200 // PDH_FMT_DOUBLE
	const maisDados = 0x800007D2
	f := pdh.NewProc("PdhGetFormattedCounterArrayW")
	var tam, qtd uint32
	if r, _, _ := f.Call(c, formato, uintptr(unsafe.Pointer(&tam)), uintptr(unsafe.Pointer(&qtd)), 0); uint32(r) != maisDados || tam == 0 {
		return nil
	}
	buf := make([]uint64, tam/8+64)
	tam = uint32(len(buf) * 8)
	if r, _, _ := f.Call(c, formato, uintptr(unsafe.Pointer(&tam)), uintptr(unsafe.Pointer(&qtd)), uintptr(unsafe.Pointer(&buf[0]))); r != 0 {
		return nil
	}
	for _, i := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), qtd) {
		if i.status <= 1 {
			r = append(r, contador{windows.UTF16PtrToString(i.nome), i.valor})
		}
	}
	return r
}

func escondido(nome string, a ...string) *exec.Cmd {
	c := exec.Command(nome, a...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

var reSSID = regexp.MustCompile(`(?m)^\s*SSID\s*:\s*(.+?)\s*$`)

func wifi() string {
	b, err := escondido("netsh", "wlan", "show", "interfaces").Output()
	if err != nil {
		return ""
	}
	if m := reSSID.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

func bluetooth() string {
	if bth.Load() != nil {
		return ""
	}
	busca := struct {
		tam                                       uint32
		autenticado, lembrado, novo, ligado, pesq int32
		mult                                      byte
		radio                                     uintptr
	}{ligado: 1}
	busca.tam = uint32(unsafe.Sizeof(busca))
	var info struct {
		tam                              uint32
		end                              uint64
		classe                           uint32
		conectado, lembrado, autenticado int32
		visto, usado                     windows.Systemtime
		nome                             [248]uint16
	}
	info.tam = uint32(unsafe.Sizeof(info))
	h, _, _ := bth.NewProc("BluetoothFindFirstDevice").Call(uintptr(unsafe.Pointer(&busca)), uintptr(unsafe.Pointer(&info)))
	if h == 0 {
		return ""
	}
	defer bth.NewProc("BluetoothFindDeviceClose").Call(h)
	return windows.UTF16ToString(info.nome[:])
}

// O Windows informa a música de qualquer player (Spotify, navegador, etc.).
// O PowerShell já vem no Windows e dá acesso a essa API.
const scriptMusica = `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)
Add-Type -AssemblyName System.Runtime.WindowsRuntime
Add-Type -AssemblyName System.Drawing
$tarefa=([System.WindowsRuntimeSystemExtensions].GetMethods()|?{$_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`1" + `'})[0]
function Espera($op,$tipo){$t=$tarefa.MakeGenericMethod($tipo).Invoke($null,@($op));if(-not $t.Wait(5000)){throw 'demorou'};$t.Result}
[void][Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager,Windows.Media.Control,ContentType=WindowsRuntime]
[void][Windows.Storage.Streams.IRandomAccessStreamWithContentType,Windows.Storage.Streams,ContentType=WindowsRuntime]
[void][Windows.Storage.Streams.IInputStream,Windows.Storage.Streams,ContentType=WindowsRuntime]
$comoStream=[IO.WindowsRuntimeStreamExtensions].GetMethod('AsStreamForRead',[Type[]]@([Windows.Storage.Streams.IInputStream]))
$g=Espera ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager]::RequestAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager])
$chave='';$capa='';$vez=0
while(Get-Process -Id PID_DO_APP -ErrorAction SilentlyContinue){
 $o=@{t='';a='';p=$false;s=0;d=0;c='';e='';f=''}
 try{
  $s=$g.GetCurrentSession()
  if($s){
   $m=Espera ($s.TryGetMediaPropertiesAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties])
   $o.f=[string]$s.SourceAppUserModelId;$o.t=[string]$m.Title;$o.a=[string]$m.Artist
   $o.p=($s.GetPlaybackInfo().PlaybackStatus.ToString() -eq 'Playing')
   $l=$s.GetTimelineProperties();$x=$l.Position.TotalSeconds
   if($o.p -and $l.LastUpdatedTime.Year -gt 2000){$x+=([DateTimeOffset]::Now-$l.LastUpdatedTime).TotalSeconds}
   $o.d=[int]$l.EndTime.TotalSeconds;$o.s=[int][Math]::Max(0,[Math]::Min($x,$l.EndTime.TotalSeconds))
   # A capa chega um pouco depois da troca de música, por isso as primeiras leituras se repetem.
   $k=$o.t+'|'+$o.a
   if($k -ne $chave){$chave=$k;$capa='';$vez=0}
   if($vez -lt 5 -or $vez%30 -eq 0){try{
    $st=Espera ($m.Thumbnail.OpenReadAsync()) ([Windows.Storage.Streams.IRandomAccessStreamWithContentType])
    $im=[Drawing.Image]::FromStream($comoStream.Invoke($null,@($st)))
    $l0=[Math]::Min($im.Width,$im.Height);$x0=($im.Width-$l0)/2;$y0=($im.Height-$l0)/2
    if($s.SourceAppUserModelId -match 'Spotify' -and $im.Width -eq 300 -and $im.Height -eq 300){$x0=33;$y0=0;$l0=234}
    $bm=New-Object Drawing.Bitmap 32,32,([Drawing.Imaging.PixelFormat]::Format24bppRgb)
    $gr=[Drawing.Graphics]::FromImage($bm);$gr.InterpolationMode='HighQualityBicubic';$gr.PixelOffsetMode='HighQuality'
    $gr.DrawImage($im,(New-Object Drawing.Rectangle 0,0,32,32),[single]$x0,[single]$y0,[single]$l0,[single]$l0,[Drawing.GraphicsUnit]::Pixel)
    $bd=$bm.LockBits((New-Object Drawing.Rectangle 0,0,32,32),'ReadOnly',$bm.PixelFormat)
    $by=New-Object byte[] 3072;[Runtime.InteropServices.Marshal]::Copy($bd.Scan0,$by,0,3072);$bm.UnlockBits($bd)
    $capa=[Convert]::ToBase64String($by);$gr.Dispose();$bm.Dispose();$im.Dispose();$st.Dispose()
   }catch{if(-not $capa){$o.e=[string]$_.Exception.Message}}}
   $vez++;$o.c=$capa
  }
 }catch{}
 [Console]::Out.WriteLine((ConvertTo-Json $o -Compress))
 Start-Sleep -Seconds 1
}`

type leitorMusica struct {
	mu sync.Mutex
	m  Musica
}

func (l *leitorMusica) Le() Musica {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m
}

func (l *leitorMusica) guarda(m Musica) {
	l.mu.Lock()
	l.m = m
	l.mu.Unlock()
}

func (l *leitorMusica) roda(registra func(string, ...any)) {
	s := strings.ReplaceAll(scriptMusica, "PID_DO_APP", itoa(windows.GetCurrentProcessId()))
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	ultimoErro := ""
	for espera := 5 * time.Second; ; espera = min(espera*2, 5*time.Minute) {
		c := escondido("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
		out, err := c.StdoutPipe()
		if err == nil {
			err = c.Start()
		}
		if err == nil {
			for sc := bufio.NewScanner(out); sc.Scan(); {
				var m Musica
				if json.Unmarshal(sc.Bytes(), &m) == nil {
					if m.Erro != "" && m.Erro != ultimoErro {
						ultimoErro = m.Erro
						registra("capa da música: %s", m.Erro)
					}
					l.guarda(m)
				}
			}
			err = c.Wait()
		}
		l.guarda(Musica{})
		registra("leitor de música parou: %v", err)
		time.Sleep(espera)
	}
}

// medidorRede soma o tráfego das placas de rede, sem contar as virtuais internas.
type medidorRede struct{ consulta, baixa, envia uintptr }

func novaRede() *medidorRede {
	m := &medidorRede{}
	if pdh.Load() != nil {
		return m
	}
	if r, _, _ := pdh.NewProc("PdhOpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&m.consulta))); r != 0 {
		return &medidorRede{}
	}
	for n, c := range map[string]*uintptr{`\Network Interface(*)\Bytes Received/sec`: &m.baixa, `\Network Interface(*)\Bytes Sent/sec`: &m.envia} {
		p, _ := windows.UTF16PtrFromString(n)
		pdh.NewProc("PdhAddEnglishCounterW").Call(m.consulta, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(c)))
	}
	pdh.NewProc("PdhCollectQueryData").Call(m.consulta)
	return m
}

func (m *medidorRede) Le() (r Rede) {
	if m.consulta != 0 {
		pdh.NewProc("PdhCollectQueryData").Call(m.consulta)
		for _, c := range contadores(m.baixa) {
			r.Baixa += c.valor
		}
		for _, c := range contadores(m.envia) {
			r.Envia += c.valor
		}
	}
	raiz, _ := windows.UTF16PtrFromString(os.Getenv("SystemDrive") + `\`)
	var livre, total uint64
	if windows.GetDiskFreeSpaceEx(raiz, &livre, &total, nil) == nil {
		r.Livre, r.Total = float64(livre), float64(total)
	}
	return
}
