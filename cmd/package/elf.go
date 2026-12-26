package main

import (
	"debug/elf"
	"fmt"
	"strings"
)

func checkLibrary(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if f.Machine != elf.EM_X86_64 || f.Type != elf.ET_DYN || f.Class != elf.ELFCLASS64 {
		return fmt.Errorf("expected a Linux amd64 shared library")
	}
	syms, err := f.DynamicSymbols()
	if err != nil {
		return err
	}
	need := map[string]bool{"cliproxy_plugin_init": true, "cliproxyPluginCall": true, "cliproxyPluginFree": true, "cliproxyPluginShutdown": true}
	versions := map[string]bool{}
	for _, s := range syms {
		if need[s.Name] && s.Section != elf.SHN_UNDEF && elf.ST_TYPE(s.Info) == elf.STT_FUNC && elf.ST_BIND(s.Info) == elf.STB_GLOBAL {
			fmt.Println("export", s.Name)
			delete(need, s.Name)
		}
		if strings.HasPrefix(s.Version, "GLIBC_") {
			versions[s.Version] = true
		}
	}
	if len(need) > 0 {
		return fmt.Errorf("missing exports %v", need)
	}
	libs, err := f.ImportedLibraries()
	if err != nil {
		return err
	}
	fmt.Println(f.Class, f.Machine, f.Type, libs, versions)
	return nil
}
