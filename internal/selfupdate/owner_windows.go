package selfupdate

import "errors"

func onlyRoot(...string) error { return errors.New("nur unter Linux möglich") }
