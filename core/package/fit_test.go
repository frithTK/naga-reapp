package ipa

import "testing"

func TestFitOldIOS(t *testing.T) {
	ok, reason := Fit(DeviceFit{ProductVersion: "17.0", Family: "iphone"}, Info{MinimumOS: "18.0"})
	if ok || reason != "нужна iOS новее" {
		t.Fatalf("%v %q", ok, reason)
	}
}

func TestFitIPadOnly(t *testing.T) {
	ok, reason := Fit(DeviceFit{ProductVersion: "17.0", Family: "iphone"}, Info{DeviceFamilies: []string{"ipad"}})
	if ok || reason != "это приложение для iPad" {
		t.Fatalf("%v %q", ok, reason)
	}
}

func TestFitDisk(t *testing.T) {
	free := int64(100)
	ok, reason := Fit(DeviceFit{ProductVersion: "17.0", Family: "iphone", DiskFree: &free}, Info{Size: 101})
	if ok || reason != "мало места" {
		t.Fatalf("%v %q", ok, reason)
	}
}

func TestFitUnknownFamilyDoesNotBlock(t *testing.T) {
	ok, reason := Fit(DeviceFit{ProductVersion: "17.0"}, Info{DeviceFamilies: []string{"ipad"}})
	if !ok || reason != "" {
		t.Fatalf("%v %q", ok, reason)
	}
}
