// mksyso 从 assets/lnfdler.ico 与 assets/logo-*.png 生成零外部依赖的：
//  1. Windows COFF x64 资源对象（cmd/lnfdler-gui/rsrc_windows_amd64.syso 与 cmd/lnfdler/rsrc_windows_amd64.syso），
//     内含 RT_ICON、RT_GROUP_ICON 及 DPI-Aware RT_MANIFEST，让生成的 .exe 在资源管理器、桌面和任务栏原生显示自定义图标；
//  2. macOS .icns 图标文件（assets/lnfdler.icns），供绿色便携 .app 包在 Finder 中显示应用图标。
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtManifest  = 24
	langNeutral = 0x0409 // English (United States) standard default
)

const dpiManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity version="1.0.0.0" processorArchitecture="amd64" name="lnfdler" type="win32"/>
  <description>轻之国度桌面客户端</description>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
    </windowsSettings>
  </application>
</assembly>
`

type icoFrame struct {
	Width      uint8
	Height     uint8
	ColorCount uint8
	Reserved   uint8
	Planes     uint16
	BitCount   uint16
	Data       []byte
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	icoBytes, err := os.ReadFile(filepath.Join(root, "assets", "lnfdler.ico"))
	if err != nil {
		fatal(err)
	}
	frames, err := parseICO(icoBytes)
	if err != nil {
		fatal(err)
	}
	syso, err := buildRsrcCOFF(frames, []byte(dpiManifest))
	if err != nil {
		fatal(err)
	}
	for _, pkg := range []string{"cmd/lnfdler-gui", "cmd/lnfdler"} {
		out := filepath.Join(root, filepath.FromSlash(pkg), "rsrc_windows_amd64.syso")
		if err := os.WriteFile(out, syso, 0o644); err != nil {
			fatal(err)
		}
		fmt.Printf("wrote %s (%d bytes)\n", out, len(syso))
	}

	if err := writeICNS(root); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "mksyso: %v\n", err)
	os.Exit(1)
}

func parseICO(b []byte) ([]icoFrame, error) {
	if len(b) < 6 {
		return nil, fmt.Errorf("ico too short")
	}
	count := int(binary.LittleEndian.Uint16(b[4:6]))
	if count == 0 || len(b) < 6+count*16 {
		return nil, fmt.Errorf("invalid ico directory")
	}
	frames := make([]icoFrame, 0, count)
	for i := 0; i < count; i++ {
		off := 6 + i*16
		sz := int(binary.LittleEndian.Uint32(b[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(b[off+12 : off+16]))
		if imgOff < 0 || imgOff+sz > len(b) {
			return nil, fmt.Errorf("ico entry %d out of bounds", i)
		}
		frames = append(frames, icoFrame{
			Width:      b[off],
			Height:     b[off+1],
			ColorCount: b[off+2],
			Reserved:   b[off+3],
			Planes:     binary.LittleEndian.Uint16(b[off+4 : off+6]),
			BitCount:   binary.LittleEndian.Uint16(b[off+6 : off+8]),
			Data:       b[imgOff : imgOff+sz],
		})
	}
	return frames, nil
}

// buildGroupIcon 构造 GRPICONDIR（RT_GROUP_ICON 二进制结构）。
func buildGroupIcon(frames []icoFrame) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // type=1 (ICO)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(frames)))
	for i, f := range frames {
		buf.WriteByte(f.Width)
		buf.WriteByte(f.Height)
		buf.WriteByte(f.ColorCount)
		buf.WriteByte(f.Reserved)
		planes := f.Planes
		if planes == 0 {
			planes = 1
		}
		bpp := f.BitCount
		if bpp == 0 {
			bpp = 32
		}
		_ = binary.Write(&buf, binary.LittleEndian, planes)
		_ = binary.Write(&buf, binary.LittleEndian, bpp)
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(f.Data)))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(i+1)) // RT_ICON id
	}
	return buf.Bytes()
}

type resLeaf struct {
	typ  uint32
	id   uint32
	data []byte
}

// buildRsrcCOFF 按 Microsoft PE/COFF 规范构造 x64 `.rsrc` .syso 文件。
func buildRsrcCOFF(frames []icoFrame, manifest []byte) ([]byte, error) {
	leaves := make([]resLeaf, 0, len(frames)+2)
	for i, f := range frames {
		leaves = append(leaves, resLeaf{typ: rtIcon, id: uint32(i + 1), data: f.Data})
	}
	leaves = append(leaves, resLeaf{typ: rtGroupIcon, id: 1, data: buildGroupIcon(frames)})
	leaves = append(leaves, resLeaf{typ: rtManifest, id: 1, data: manifest})

	// 按 Type -> ID -> Lang(0x0409) 三层树组织。Type 必须严格升序排列：3, 14, 24。
	type typeBucket struct {
		typ   uint32
		items []resLeaf
	}
	buckets := []typeBucket{
		{typ: rtIcon, items: leaves[:len(frames)]},
		{typ: rtGroupIcon, items: []resLeaf{leaves[len(frames)]}},
		{typ: rtManifest, items: []resLeaf{leaves[len(frames)+1]}},
	}

	// 计算每一层的字节偏移，全部在单个 `.rsrc` section 内完成。
	const (
		dirHdrSize   = 16
		dirEntrySize = 8
		dataEntSize  = 16
	)
	off := uint32(0)

	// Root dir (Type level)
	rootOff := off
	off += dirHdrSize + uint32(len(buckets))*dirEntrySize

	// Type subdirs (ID level)
	idDirOffs := make([]uint32, len(buckets))
	for i, b := range buckets {
		idDirOffs[i] = off
		off += dirHdrSize + uint32(len(b.items))*dirEntrySize
	}

	// Lang subdirs (1 entry each)
	langDirOffs := make([][]uint32, len(buckets))
	for i, b := range buckets {
		langDirOffs[i] = make([]uint32, len(b.items))
		for j := range b.items {
			langDirOffs[i][j] = off
			off += dirHdrSize + dirEntrySize
		}
	}

	// Data entries (16 bytes each)
	dataEntOffs := make([][]uint32, len(buckets))
	for i, b := range buckets {
		dataEntOffs[i] = make([]uint32, len(b.items))
		for j := range b.items {
			dataEntOffs[i][j] = off
			off += dataEntSize
		}
	}

	// Raw payload blobs (8-byte aligned)
	payloadOffs := make([][]uint32, len(buckets))
	for i, b := range buckets {
		payloadOffs[i] = make([]uint32, len(b.items))
		for j, it := range b.items {
			for off%8 != 0 {
				off++
			}
			payloadOffs[i][j] = off
			off += uint32(len(it.data))
		}
	}
	for off%4 != 0 {
		off++
	}
	secSize := off

	// 序列化 `.rsrc` section 数据 & 记录 ADDR32NB 重定位项
	sec := make([]byte, secSize)
	writeDirHdr := func(pos uint32, idCount uint16) {
		binary.LittleEndian.PutUint16(sec[pos+12:pos+14], 0)       // NumberOfNamedEntries
		binary.LittleEndian.PutUint16(sec[pos+14:pos+16], idCount) // NumberOfIdEntries
	}
	writeDirEnt := func(pos, id, target uint32, isDir bool) {
		binary.LittleEndian.PutUint32(sec[pos:pos+4], id)
		v := target
		if isDir {
			v |= 0x80000000
		}
		binary.LittleEndian.PutUint32(sec[pos+4:pos+8], v)
	}

	// Root
	writeDirHdr(rootOff, uint16(len(buckets)))
	for i, b := range buckets {
		writeDirEnt(rootOff+dirHdrSize+uint32(i)*dirEntrySize, b.typ, idDirOffs[i], true)
	}

	type reloc struct {
		vaddr uint32
	}
	var relocs []reloc

	for i, b := range buckets {
		writeDirHdr(idDirOffs[i], uint16(len(b.items)))
		for j, it := range b.items {
			writeDirEnt(idDirOffs[i]+dirHdrSize+uint32(j)*dirEntrySize, it.id, langDirOffs[i][j], true)
			writeDirHdr(langDirOffs[i][j], 1)
			writeDirEnt(langDirOffs[i][j]+dirHdrSize, langNeutral, dataEntOffs[i][j], false)

			deOff := dataEntOffs[i][j]
			pOff := payloadOffs[i][j]
			binary.LittleEndian.PutUint32(sec[deOff:deOff+4], pOff)
			binary.LittleEndian.PutUint32(sec[deOff+4:deOff+8], uint32(len(it.data)))
			binary.LittleEndian.PutUint32(sec[deOff+8:deOff+12], 0)  // CodePage
			binary.LittleEndian.PutUint32(sec[deOff+12:deOff+16], 0) // Reserved
			relocs = append(relocs, reloc{vaddr: deOff})

			copy(sec[pOff:pOff+uint32(len(it.data))], it.data)
		}
	}

	// 装配 COFF Object (1 Section `.rsrc`, 1 Symbol `.rsrc`, N relocs)
	const (
		fileHdrSize  = 20
		secHdrSize   = 40
		relocSize    = 10
		symSize      = 18
		secAlignFlag = 0x00400000                // IMAGE_SCN_ALIGN_8BYTES
		secRsrcFlags = 0x40000040 | secAlignFlag // CNT_INITIALIZED_DATA | MEM_READ
		relAddr32NB  = 0x0003                    // IMAGE_REL_AMD64_ADDR32NB
		coffMachine  = 0x8664                    // IMAGE_FILE_MACHINE_AMD64
		symClassStat = 3
	)
	secDataOff := uint32(fileHdrSize + secHdrSize)
	relocOff := secDataOff + secSize
	symTableOff := relocOff + uint32(len(relocs))*relocSize

	var obj bytes.Buffer
	// COFF Header
	_ = binary.Write(&obj, binary.LittleEndian, uint16(coffMachine))
	_ = binary.Write(&obj, binary.LittleEndian, uint16(1)) // NumberOfSections
	_ = binary.Write(&obj, binary.LittleEndian, uint32(0)) // TimeDateStamp
	_ = binary.Write(&obj, binary.LittleEndian, uint32(symTableOff))
	_ = binary.Write(&obj, binary.LittleEndian, uint32(1)) // NumberOfSymbols
	_ = binary.Write(&obj, binary.LittleEndian, uint16(0)) // SizeOfOptionalHeader
	_ = binary.Write(&obj, binary.LittleEndian, uint16(0)) // Characteristics

	// Section Header ".rsrc"
	var secName [8]byte
	copy(secName[:], ".rsrc")
	obj.Write(secName[:])
	_ = binary.Write(&obj, binary.LittleEndian, uint32(0)) // VirtualSize (0 in obj)
	_ = binary.Write(&obj, binary.LittleEndian, uint32(0)) // VirtualAddress
	_ = binary.Write(&obj, binary.LittleEndian, uint32(secSize))
	_ = binary.Write(&obj, binary.LittleEndian, uint32(secDataOff))
	_ = binary.Write(&obj, binary.LittleEndian, uint32(relocOff))
	_ = binary.Write(&obj, binary.LittleEndian, uint32(0)) // PointerToLinenumbers
	_ = binary.Write(&obj, binary.LittleEndian, uint16(len(relocs)))
	_ = binary.Write(&obj, binary.LittleEndian, uint16(0)) // NumberOfLinenumbers
	_ = binary.Write(&obj, binary.LittleEndian, uint32(secRsrcFlags))

	// Section raw data
	obj.Write(sec)

	// Relocations referencing symbol 0 (`.rsrc`)
	for _, r := range relocs {
		_ = binary.Write(&obj, binary.LittleEndian, r.vaddr)
		_ = binary.Write(&obj, binary.LittleEndian, uint32(0)) // SymbolTableIndex=0
		_ = binary.Write(&obj, binary.LittleEndian, uint16(relAddr32NB))
	}

	// Symbol table: 1 symbol `.rsrc` (SectionNumber=1, StorageClass=STATIC)
	obj.Write(secName[:])
	_ = binary.Write(&obj, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&obj, binary.LittleEndian, uint16(1)) // SectionNumber
	_ = binary.Write(&obj, binary.LittleEndian, uint16(0)) // Type
	obj.WriteByte(symClassStat)
	obj.WriteByte(0) // NumberOfAuxSymbols

	// String table size (4 bytes header = empty)
	_ = binary.Write(&obj, binary.LittleEndian, uint32(4))

	return obj.Bytes(), nil
}

// writeICNS 从 PNG 图标生成 macOS .icns 包（用于 .app 便携应用显示图标）。
func writeICNS(root string) error {
	chunks := []struct {
		tag  string
		file string
	}{
		{"ic07", "assets/logo-128.png"},
		{"ic08", "assets/logo-256.png"},
		{"ic09", "assets/logo-512.png"},
	}
	var body bytes.Buffer
	for _, ch := range chunks {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ch.file)))
		if err != nil {
			continue
		}
		body.WriteString(ch.tag)
		_ = binary.Write(&body, binary.BigEndian, uint32(8+len(data)))
		body.Write(data)
	}
	var icns bytes.Buffer
	icns.WriteString("icns")
	_ = binary.Write(&icns, binary.BigEndian, uint32(8+body.Len()))
	icns.Write(body.Bytes())
	out := filepath.Join(root, "assets", "lnfdler.icns")
	if err := os.WriteFile(out, icns.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s (%d bytes)\n", out, icns.Len())
	return nil
}
