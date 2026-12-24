package main

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// O Windows deixa ler as notificações depois que a pessoa autoriza. O programa só
// olha as do WhatsApp, e nada é guardado em arquivo nem enviado.
const scriptMensagens = `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)
function Diz($o){[Console]::Out.WriteLine((ConvertTo-Json $o -Compress -Depth 4))}
try{
 Add-Type -AssemblyName System.Runtime.WindowsRuntime
 $tarefa=([System.WindowsRuntimeSystemExtensions].GetMethods()|?{$_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation` + "`1" + `'})[0]
 function Espera($op,$tipo){$t=$tarefa.MakeGenericMethod($tipo).Invoke($null,@($op));if(-not $t.Wait(60000)){throw 'demorou'};$t.Result}
 [void][Windows.UI.Notifications.Management.UserNotificationListener,Windows.UI.Notifications.Management,ContentType=WindowsRuntime]
 [void][Windows.UI.Notifications.UserNotification,Windows.UI.Notifications,ContentType=WindowsRuntime]
 $l=[Windows.UI.Notifications.Management.UserNotificationListener]::Current
 $a=Espera ($l.RequestAccessAsync()) ([Windows.UI.Notifications.Management.UserNotificationListenerAccessStatus])
 if($a.ToString() -ne 'Allowed'){Diz @{e='negado'};exit}
}catch{Diz @{e=[string]$_.Exception.Message};exit}
while(Get-Process -Id PID_DO_APP -ErrorAction SilentlyContinue){
 try{
  $m=@()
  $ns=Espera ($l.GetNotificationsAsync([Windows.UI.Notifications.NotificationKinds]::Toast)) ([System.Collections.Generic.IReadOnlyList[Windows.UI.Notifications.UserNotification]])
  foreach($n in ($ns|Sort-Object CreationTime -Descending)){
   if(($n.AppInfo.AppUserModelId+' '+$n.AppInfo.DisplayInfo.DisplayName) -notmatch 'WhatsApp'){continue}
   $t=@($n.Notification.Visual.GetBinding('ToastGeneric').GetTextElements()|%{[string]$_.Text})
   if($t.Count -ge 2){$m+=@{q=$t[0];t=($t[1..($t.Count-1)] -join ' ')}}
   if($m.Count -ge 3){break}
  }
  Diz @{m=@($m)}
 }catch{Diz @{e=[string]$_.Exception.Message}}
 Start-Sleep -Seconds 3
}`

// rodaPowerShell executa um script e entrega cada linha que ele escreve.
func rodaPowerShell(script string, linha func([]byte), segue func() bool) error {
	u := utf16.Encode([]rune(strings.ReplaceAll(script, "PID_DO_APP", itoa(windows.GetCurrentProcessId()))))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	c := escondido("powershell.exe", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		linha(sc.Bytes())
		if !segue() {
			c.Process.Kill()
			break
		}
	}
	return c.Wait()
}

func (a *app) leMensagens(registra func(string, ...any)) {
	ligadas := func() bool { return a.cfg.Le().Mensagens }
	ultimo := ""
	poe := func(m []Mensagem, situacao string) {
		a.muda(func(e *Estado) { e.Mensagens = m })
		a.mu.Lock()
		a.mensagemOK = situacao
		a.mu.Unlock()
		if situacao != ultimo {
			ultimo = situacao
			registra("mensagens: %s", ou(situacao, "desligadas"))
		}
	}
	for {
		if !ligadas() {
			poe(nil, "")
			time.Sleep(time.Second)
			continue
		}
		rodaPowerShell(scriptMensagens, func(b []byte) {
			var r struct {
				M []Mensagem `json:"m"`
				E string     `json:"e"`
			}
			switch {
			case json.Unmarshal(b, &r) != nil:
			case r.E == "negado":
				poe(nil, "O Windows não deixou ler as notificações. Libere em Configurações, Privacidade, Notificações.")
			case r.E != "":
				registra("mensagens: %s", r.E)
				poe(nil, "Não consegui ler as notificações neste computador.")
			default:
				poe(r.M, "Lendo só as notificações do WhatsApp")
			}
		}, ligadas)
		for i := 0; i < 60 && ligadas(); i++ {
			time.Sleep(time.Second)
		}
	}
}
