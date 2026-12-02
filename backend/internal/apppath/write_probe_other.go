//go:build !windows

package apppath

func windowsStandardDirWritable(dir string) bool {
	return dirWritable(dir)
}
