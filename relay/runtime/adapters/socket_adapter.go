//go:build unix

package adapters

import (
	"os"
	"syscall"
)

const descriptorBytes = 4

func rightsOf(fd uintptr) []byte {
	return syscall.UnixRights(int(fd))
}

func rightsRoom() int {
	return syscall.CmsgSpace(descriptorBytes)
}

func isCut(flags int) bool {
	return flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0
}

func descriptor(rights []byte) (*os.File, error) {
	if len(rights) == 0 {
		return nil, nil
	}
	messages, err := syscall.ParseSocketControlMessage(rights)
	if err != nil {
		return nil, err
	}
	if len(messages) != 1 {
		return nil, errDescriptors
	}
	held, err := syscall.ParseUnixRights(&messages[0])
	if err != nil {
		return nil, err
	}
	if len(held) != 1 {
		return nil, errDescriptors
	}
	return os.NewFile(uintptr(held[0]), "passed"), nil
}
