package svc

import "testing"

func TestNilServiceContextClose(t *testing.T) {
	var sc *ServiceContext
	sc.Close()
}
