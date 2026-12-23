package engine

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

const terminalManifest = `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10" xmlns:desktop4="http://schemas.microsoft.com/appx/manifest/desktop/windows10/4" xmlns:desktop5="x" xmlns:desktop9="y">
 <Applications><Application Id="App"><uap:VisualElements Square44x44Logo="Images\Square44x44Logo.png"/><Extensions>
  <desktop4:Extension Category="windows.fileExplorerContextMenus"><desktop4:FileExplorerContextMenus>
   <desktop5:ItemType Type="Directory">
     <desktop5:Verb Id="OpenTerminalHere" Clsid="9F156763-7844-4DC4-B2B1-901F640F5155" />
   </desktop5:ItemType>
   <desktop5:ItemType Type="Directory\Background">
     <desktop5:Verb Id="OpenTerminalHere" Clsid="{9f156763-7844-4DC4-B2B1-901F640F5155}" /><desktop5:Verb Id="Other" Clsid="11111111-7844-4DC4-B2B1-901F640F5155" />
   </desktop5:ItemType>
   <desktop4:ItemType Type=".png"><desktop4:Verb Id="Edit" Clsid="22222222-7844-4DC4-B2B1-901F640F5155"/></desktop4:ItemType>
  </desktop4:FileExplorerContextMenus></desktop4:Extension>
  <desktop9:Extension Category="windows.fileExplorerClassicContextMenuHandler"><desktop9:FileExplorerClassicContextMenuHandler>
   <desktop9:ExtensionHandler Type="*" Clsid="33333333-7844-4DC4-B2B1-901F640F5155"/>
  </desktop9:FileExplorerClassicContextMenuHandler></desktop9:Extension>
 </Extensions></Application></Applications></Package>`

func TestMenuOfPackage(t *testing.T) {
	m := menuOfPackage(terminalManifest)
	if got := fmt.Sprint(m); got != `map[{11111111-7844-4dc4-b2b1-901f640f5155}:[back] {22222222-7844-4dc4-b2b1-901f640f5155}:[files] {33333333-7844-4dc4-b2b1-901f640f5155}:[files] {9f156763-7844-4dc4-b2b1-901f640f5155}:[folders back]]` {
		t.Error(got)
	}
	if len(menuOfPackage("<Package/>")) != 0 {
		t.Error("nothing there")
	}
	for id := range menuOfWindows {
		if !classID.MatchString(id) {
			t.Error("not a number of a part:", id)
		}
	}
}

func TestPackageNames(t *testing.T) {
	const full = "Microsoft.WindowsNotepad_11.2508.26.0_x64__8wekyb3d8bbwe"
	at := "@{" + full + "?ms-resource://"
	for short, want := range map[string][]string{
		"Notepad": nil, "": nil, "@{x?ms-resource://y/z}": nil,
		"ms-resource:AppName":                    {at + "Microsoft.WindowsNotepad/resources/AppName}", at + "Microsoft.WindowsNotepad/AppName}"},
		"ms-resource:Clipchamp/AppName":          {at + "Microsoft.WindowsNotepad/resources/Clipchamp/AppName}", at + "Microsoft.WindowsNotepad/Clipchamp/AppName}"},
		"ms-resource:/Files/AppName":             {at + "Microsoft.WindowsNotepad/Files/AppName}"},
		"MS-Resource:///Resources/AppName":       {at + "Microsoft.WindowsNotepad/Resources/AppName}"},
		"ms-resource://Other.App/resources/Name": {at + "Other.App/resources/Name}"},
	} {
		if got := resourceNames(full, short); !slices.Equal(got, want) {
			t.Errorf("%q gives %q", short, got)
		}
	}
	// the words stand in the second place, the first one is not known
	say := func(s string) string {
		switch s {
		case at + "Microsoft.WindowsNotepad/Resources/AppStoreName}":
			return "دفترچه یادداشت"
		case at + "Microsoft.WindowsNotepad/resources/Strange}":
			return "ms-resource:Strange"
		case "Editor":
			return s
		}
		return ""
	}
	for s, want := range map[string]string{"ms-resource:Resources/AppStoreName": "دفترچه یادداشت", "ms-resource:Strange": "", "ms-resource:No": "", "Editor": "Editor"} {
		if got := ofPackage(full, s, say); got != want {
			t.Errorf("%q says %q", s, got)
		}
	}
	for name, want := range map[string]string{full: "Windows Notepad", "Clipchamp.Clipchamp_4_x64__y": "Clipchamp", "Microsoft.Paint_1": "Paint", "NVIDIACorp.NVIDIAControlPanel_8": "NVIDIA Control Panel", "OpenAI.ChatGPT-Desktop_1": "Chat GPT Desktop", "Claude.App_1": "Claude", "Tool": "Tool"} {
		if got := friendly(name); got != want {
			t.Errorf("%s becomes %q", name, got)
		}
	}
	if got := makerOfPackage(full, "<Properties><PublisherDisplayName> Fish &amp; Chips </PublisherDisplayName>", func(s string) string { return s }); got != "Fish & Chips" {
		t.Errorf("maker %q", got)
	}
}

func TestDevices(t *testing.T) {
	d, ok := deviceFrom(`PCI\VEN_8086&DEV_A379\3&11583659&0&FA`, " PCI Device ", "", 28, []string{`PCI\VEN_8086&DEV_A379&SUBSYS_7B171462&REV_10`, `PCI\VEN_8086&DEV_A379`})
	if !ok || d.Why != "driver" || d.Name != "PCI Device" || d.Search != driverCatalogue+"PCI%5CVEN_8086%26DEV_A379" {
		t.Errorf("%+v", d)
	}
	for id, want := range map[string]string{`USB\VID_0BDA&PID_8153&REV_3000`: `USB\VID_0BDA&PID_8153`, `HDAUDIO\FUNC_01&VEN_10EC&DEV_0897&SUBSYS_1`: `HDAUDIO\FUNC_01&VEN_10EC&DEV_0897`, `ACPI\PNP0C0A`: "", `ROOT\X`: ""} {
		if got := partNumber([]string{id}); got != want {
			t.Errorf("%s gives %q", id, got)
		}
	}
	if _, ok := deviceFrom("x", "Printer", "", 45, nil); ok {
		t.Error("something that is not plugged in is no problem")
	}
	if _, ok := deviceFrom(`SWD\MSRRAS\MS_NDISWANIP`, "WAN Miniport (IP)", "Net", 56, nil); ok {
		t.Error("an end for VPNs is no part of the PC")
	}
	if d, ok := deviceFrom(`USB\X`, "Modem", "Net", 56, nil); !ok || d.Why != "restart" {
		t.Errorf("still being set up: %+v", d)
	}
	l := []Device{{Name: "b", Why: "off"}, {Name: "c", Why: "fault"}, {Name: "z", Why: "driver"}, {Name: "A", Why: "driver"}}
	sortDevices(l)
	if l[0].Name != "A" || l[3].Name != "b" {
		t.Errorf("order %+v", l)
	}
	t.Logf("%+v", brokenDevices())
}

func (p *pc) menu(on bool, ids ...string) map[string]MenuItem {
	p.t.Helper()
	b, _ := json.Marshal(map[string]any{"ids": ids, "enabled": on})
	r, err := p.e.Call("Menu", b)
	if err != nil {
		p.t.Fatal(err)
	}
	m := map[string]MenuItem{}
	for _, x := range r.([]MenuItem) {
		m[x.Name] = x
	}
	return m
}

func TestMenu(t *testing.T) {
	p := newPC(t)
	put := prepareMenu(t, p) // two programs, one with a part and one with a command, and an app from the Store
	if !put {
		t.Skip("only in Windows")
	}
	m := p.menu(true)
	for name, where := range map[string][]string{"Zipper": {"files", "folders"}, "Open with Editor": {"files", "folders", "back"}, "Terminal": {"folders", "back"}} {
		x, ok := m[name]
		if !ok || !slices.Equal(x.Where, where) || !x.On {
			t.Errorf("%s: %+v", name, x)
			continue
		}
		if y := p.menu(false, x.ID)[name]; y.On || y.ID != x.ID {
			t.Errorf("%s is still on: %+v", name, y)
		}
		if y := p.menu(true, x.ID)[name]; !y.On {
			t.Errorf("%s did not come back: %+v", name, y)
		}
	}
	for _, name := range []string{"Seldom", "Notepad of Windows"} {
		if _, ok := m[name]; ok {
			t.Error("should not be in the list:", name)
		}
	}
	if _, err := p.e.Call("Menu", []byte(`{"ids":["x"],"enabled":false}`)); err == nil {
		t.Error("an unknown entry")
	}
}
