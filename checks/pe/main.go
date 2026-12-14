// Command pe verifies the Windows release artifact on any build host.
package main

import (
	"debug/pe"
	"encoding/binary"
	"fmt"
	"log"
	"os"
)

func main() {
	f, err := pe.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	header, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		log.Fatal("expected 64-bit Windows GUI binary")
	}
	section := f.Section(".rsrc")
	if section == nil {
		log.Fatal("no embedded resources")
	}
	data, err := section.Data()
	if err != nil {
		log.Fatal(err)
	}
	// Each root resource entry names one type and points to a child directory.
	le := binary.LittleEndian
	count := func(offset int) int { return int(le.Uint16(data[offset+12:])) + int(le.Uint16(data[offset+14:])) }
	types := map[uint32]int{}
	for i := range count(0) {
		entry := data[16+i*8:]
		if offset := le.Uint32(entry[4:]); offset>>31 == 1 {
			types[le.Uint32(entry)] = count(int(offset & 0x7fffffff))
		}
	}
	if types[3] < 5 || types[14] < 1 {
		log.Fatalf("expected multiple embedded icons and group, got %v", types)
	}
	fmt.Printf("Windows GUI, %d embedded icons\n", types[3])
}
