package main

import (
	"archive/zip"
	"crypto/rand"
	"hash/crc32"
	"io"
)

// zipKeys is the state of the classic ZIP encryption (APPNOTE 6.1). It is weak
// against an expert, and more built-in unzip tools open it than AES.
type zipKeys [3]uint32

func (keys *zipKeys) update(plain byte) {
	keys[0] = crc32.IEEETable[byte(keys[0])^plain] ^ keys[0]>>8
	keys[1] = (keys[1]+keys[0]&0xff)*134775813 + 1
	keys[2] = crc32.IEEETable[byte(keys[2])^byte(keys[1]>>24)] ^ keys[2]>>8
}

func (keys *zipKeys) mask() byte {
	low := keys[2]&0xffff | 2
	return byte(low * (low ^ 1) >> 8)
}

func newZipKeys(password string) zipKeys {
	keys := zipKeys{0x12345678, 0x23456789, 0x34567890}
	for index := range len(password) {
		keys.update(password[index])
	}
	return keys
}

type zipEncrypter struct {
	writer io.Writer
	keys   zipKeys
	// salt goes out before the first byte of the member.
	salt []byte
}

func (encrypter *zipEncrypter) Write(data []byte) (int, error) {
	encrypted := make([]byte, 0, len(encrypter.salt)+len(data))
	for _, part := range [][]byte{encrypter.salt, data} {
		for _, plain := range part {
			encrypted = append(encrypted, plain^encrypter.keys.mask())
			encrypter.keys.update(plain)
		}
	}
	encrypter.salt = nil
	if _, err := encrypter.writer.Write(encrypted); err != nil {
		return 0, err
	}
	return len(data), nil
}

func (encrypter *zipEncrypter) Close() error {
	if encrypter.salt == nil {
		return nil
	}
	_, err := encrypter.Write(nil)
	return err
}

// createEncrypted adds a stored member. Readers compare the last salt byte
// with the member's time to refuse a wrong password early.
func createEncrypted(archive *zip.Writer, header *zip.FileHeader, password string) (io.Writer, error) {
	header.Method = zip.Store
	header.Flags |= 1
	archive.RegisterCompressor(zip.Store, func(writer io.Writer) (io.WriteCloser, error) {
		salt := make([]byte, 12)
		// rand.Read never fails
		_, _ = rand.Read(salt)
		salt[11] = byte(header.Modified.Hour()<<3 | header.Modified.Minute()>>3)
		return &zipEncrypter{writer: writer, keys: newZipKeys(password), salt: salt}, nil
	})
	return archive.CreateHeader(header)
}
