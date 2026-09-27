package ipa

// DeviceFit is the known slice of a phone. Empty fields are unknown, not "fits all".
type DeviceFit struct {
	ProductVersion string
	Family         string
	DiskFree       *int64
	Capabilities   []string
}

// Fit reports the first known reason a package will not install.
// ok is false only together with a non-empty reason.
func Fit(device DeviceFit, pkg Info) (bool, string) {
	if pkg.MinimumOS != "" && device.ProductVersion != "" && TooNew(pkg.MinimumOS, device.ProductVersion) {
		return false, "нужна iOS новее"
	}
	if reason := familyReason(device.Family, pkg.DeviceFamilies); reason != "" {
		return false, reason
	}
	if device.DiskFree != nil && pkg.Size > 0 && pkg.Size > *device.DiskFree {
		return false, "мало места"
	}
	if len(device.Capabilities) > 0 {
		have := map[string]bool{}
		for _, c := range device.Capabilities {
			have[c] = true
		}
		for _, need := range pkg.RequiredCapabilities {
			if !have[need] {
				return false, "модели не хватает возможности"
			}
		}
	}
	return true, ""
}

func familyReason(phone string, families []string) string {
	if phone == "" || len(families) == 0 {
		return ""
	}
	only := families[0]
	for _, f := range families[1:] {
		if f != only {
			return ""
		}
	}
	if only == "ipad" && phone == "iphone" {
		return "это приложение для iPad"
	}
	if only == "iphone" && phone == "ipad" {
		return "это приложение для iPhone"
	}
	return ""
}
