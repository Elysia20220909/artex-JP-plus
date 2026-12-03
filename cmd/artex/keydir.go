package main

// keyDir は、jwt.key を置くフォルダーを決める（RFC 0006）。骨組みだけ。中身は次のコミットで入る。
func keyDir(getenv func(string) string, baseDir, dataDir string) (string, error) {
	return baseDir, nil
}
