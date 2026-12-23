package engine

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

// ask puts a question to Windows Management. It gives up after the limit, because a broken drive or service can keep
// the answer back for minutes.
func ask(limit time.Duration, namespace, query string, props ...string) ([]map[string]any, error) {
	type answer struct {
		rows []map[string]any
		err  error
	}
	c := make(chan answer, 1)
	go func() {
		var a answer
		defer func() {
			if r := recover(); r != nil {
				a.err = errors.New("no answer from Windows Management")
			}
			c <- a
		}()
		a.rows, a.err = askNow(namespace, query, props)
	}()
	select {
	case a := <-c:
		return a.rows, a.err
	case <-time.After(limit):
		return nil, errors.New("Windows Management does not answer")
	}
}

func askNow(namespace, query string, props []string) (rows []map[string]any, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err = ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oe *ole.OleError
		if !errors.As(err, &oe) || oe.Code() != 1 { // 1: already done on this thread
			return nil, err
		}
	}
	defer ole.CoUninitialize()
	unknown, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		return nil, err
	}
	defer unknown.Release()
	locator, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return nil, err
	}
	defer locator.Release()
	service, err := oleutil.CallMethod(locator, "ConnectServer", ".", namespace)
	if err != nil {
		return nil, err
	}
	defer service.Clear()
	result, err := oleutil.CallMethod(service.ToIDispatch(), "ExecQuery", query)
	if err != nil {
		return nil, err
	}
	defer result.Clear()
	err = oleutil.ForEach(result.ToIDispatch(), func(v *ole.VARIANT) error {
		item := v.ToIDispatch()
		if item == nil {
			return nil
		}
		defer item.Release()
		row := map[string]any{}
		for _, p := range props {
			val, err := oleutil.GetProperty(item, p)
			if err != nil {
				continue
			}
			if val.VT&ole.VT_ARRAY != 0 {
				if a := val.ToArray(); a != nil {
					row[p] = a.ToValueArray()
				}
			} else {
				row[p] = val.Value()
			}
			_ = val.Clear()
		}
		rows = append(rows, row)
		return nil
	})
	return rows, err
}

func number(v any) int64 {
	switch x := v.(type) {
	case int8:
		return int64(x)
	case int16:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case int:
		return int64(x)
	case uint8:
		return int64(x)
	case uint16:
		return int64(x)
	case uint32:
		return int64(x)
	case uint64:
		return int64(x)
	case float64:
		return int64(x)
	case bool:
		if x {
			return 1
		}
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

func text(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
func yes(v any) bool    { return number(v) != 0 }

// moment reads the date form of Windows Management: 20261223041500.000000+240, the zone in minutes.
func moment(v any) int64 {
	s := text(v)
	if len(s) < 14 {
		return 0
	}
	zone := time.UTC
	if i := strings.LastIndexAny(s, "+-"); i > 14 {
		if n, err := strconv.Atoi(s[i:]); err == nil {
			zone = time.FixedZone("", n*60)
		}
	}
	t, err := time.ParseInLocation("20060102150405", s[:14], zone)
	if err != nil {
		return 0
	}
	return t.Unix()
}

// ---- the event log ----------------------------------------------------------------------------------

var (
	wevtapi       = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtQuery  = wevtapi.NewProc("EvtQuery")
	procEvtNext   = wevtapi.NewProc("EvtNext")
	procEvtRender = wevtapi.NewProc("EvtRender")
	procEvtClose  = wevtapi.NewProc("EvtClose")
)

// events reads matching entries of a Windows log as XML, newest first, at most limit of them.
func events(channel, xpath string, limit int) ([]string, error) {
	if err := wevtapi.Load(); err != nil {
		return nil, err
	}
	q, _, err := procEvtQuery.Call(0, uintptr(unsafe.Pointer(u16(channel))), uintptr(unsafe.Pointer(u16(xpath))), 0x1|0x200)
	if q == 0 {
		return nil, err
	}
	defer procEvtClose.Call(q)
	var out []string
	buf := make([]uint16, 32768)
	for len(out) < limit {
		var h [64]uintptr
		var n uint32
		if r, _, _ := procEvtNext.Call(q, uintptr(len(h)), uintptr(unsafe.Pointer(&h[0])), 3000, 0, uintptr(unsafe.Pointer(&n))); r == 0 {
			break
		}
		for i := 0; i < int(n); i++ {
			var used, props uint32
			if r, _, _ := procEvtRender.Call(0, h[i], 1, uintptr(len(buf)*2), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props))); r != 0 {
				out = append(out, windows.UTF16ToString(buf[:min(int(used/2), len(buf))]))
			}
			procEvtClose.Call(h[i])
		}
	}
	return out, nil
}
