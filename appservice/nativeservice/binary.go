package nativeservice

import (
	"debug/elf"
	"debug/pe"
	"encoding/binary"
	"io"
)

func validateELF(r io.ReaderAt, header [64]byte, arch string, formatError error) error {
	word := binary.LittleEndian.Uint16
	kind, machine := elf.Type(word(header[16:])), elf.Machine(word(header[18:]))
	if (kind != elf.ET_EXEC && kind != elf.ET_DYN) ||
		(arch == "amd64" && machine != elf.EM_X86_64) ||
		(arch == "arm64" && machine != elf.EM_AARCH64) ||
		(arch != "amd64" && arch != "arm64") {
		return formatError
	}
	entry := binary.LittleEndian.Uint64(header[24:])
	offset := binary.LittleEndian.Uint64(header[32:])
	count := word(header[56:])
	if entry == 0 || offset > MaxUpload || count == 0 || count > 4096 || word(header[54:]) != 56 {
		return formatError
	}
	var program [56]byte
	for i := uint16(0); i < count; i++ {
		if _, err := r.ReadAt(program[:], int64(offset)+int64(i)*56); err != nil {
			return formatError
		}
		kind := elf.ProgType(binary.LittleEndian.Uint32(program[0:]))
		flags := elf.ProgFlag(binary.LittleEndian.Uint32(program[4:]))
		address := binary.LittleEndian.Uint64(program[16:])
		size := binary.LittleEndian.Uint64(program[40:])
		if kind == elf.PT_LOAD && flags&elf.PF_X != 0 && entry >= address && entry-address < size {
			return nil
		}
	}
	return formatError
}

func validatePE(r io.ReaderAt, arch string, formatError error) error {
	var dos [64]byte
	if _, err := r.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" || arch != "amd64" {
		return formatError
	}
	offset := binary.LittleEndian.Uint32(dos[60:])
	var header [64]byte
	if offset < 64 || offset > MaxUpload || !readPEHeader(r, header[:], int64(offset)) {
		return formatError
	}
	return nil
}

func readPEHeader(r io.ReaderAt, header []byte, offset int64) bool {
	_, err := r.ReadAt(header, offset)
	if err != nil || string(header[:4]) != "PE\x00\x00" {
		return false
	}
	word := binary.LittleEndian.Uint16
	machine, flags := word(header[4:]), word(header[22:])
	return machine == pe.IMAGE_FILE_MACHINE_AMD64 && word(header[6:]) != 0 && word(header[20:]) >= 112 &&
		flags&pe.IMAGE_FILE_EXECUTABLE_IMAGE != 0 && flags&pe.IMAGE_FILE_DLL == 0 &&
		word(header[24:]) == 0x20b && binary.LittleEndian.Uint32(header[40:]) != 0
}

const maxLogBytes = 128 << 10

type logTail []byte

func (tail *logTail) Write(data []byte) (int, error) {
	if len(data) >= maxLogBytes {
		*tail = append((*tail)[:0], data[len(data)-maxLogBytes:]...)
		return len(data), nil
	}
	if excess := len(*tail) + len(data) - maxLogBytes; excess > 0 {
		copy(*tail, (*tail)[excess:])
		*tail = (*tail)[:len(*tail)-excess]
	}
	*tail = append(*tail, data...)
	return len(data), nil
}
