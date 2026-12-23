package engine

import (
	"cmp"

	"golang.org/x/sys/windows"
)

// brokenDevices asks Windows about every part that is plugged in and gives those with a problem.
func brokenDevices() []Device {
	out := []Device{}
	set, err := windows.SetupDiGetClassDevsEx(nil, "", 0, windows.DIGCF_PRESENT|windows.DIGCF_ALLCLASSES, 0, "")
	if err != nil {
		return out
	}
	defer set.Close()
	for i := 0; ; i++ {
		x, err := set.EnumDeviceInfo(i)
		if err == windows.ERROR_NO_MORE_ITEMS || i > 10000 {
			break
		}
		if err != nil {
			continue
		}
		var status, problem uint32
		if windows.CM_Get_DevNode_Status(&status, &problem, x.DevInst, 0) != nil || status&windows.DN_HAS_PROBLEM == 0 {
			continue
		}
		str := func(p windows.SPDRP) string {
			v, _ := set.DeviceRegistryProperty(x, p)
			s, _ := v.(string)
			return s
		}
		hardware, _ := set.DeviceRegistryProperty(x, windows.SPDRP_HARDWAREID)
		ids, _ := hardware.([]string)
		id, _ := set.DeviceInstanceID(x)
		if d, ok := deviceFrom(id, cmp.Or(str(windows.SPDRP_FRIENDLYNAME), str(windows.SPDRP_DEVICEDESC)), str(windows.SPDRP_CLASS), problem, ids); ok {
			out = append(out, d)
		}
	}
	sortDevices(out)
	return out
}
