//go:build !unix

package adapters

import "os"

func rightsOf(uintptr) []byte {
	return nil
}

func rightsRoom() int {
	return 0
}

func isCut(int) bool {
	return false
}

func descriptor(rights []byte) (*os.File, error) {
	if len(rights) == 0 {
		return nil, nil
	}
	return nil, errDescriptors
}
