package service

import (
	"hermes-router/pkg/config/global"
	"hermes-router/pkg/utils/httputil"
	"net/http"
)

func (s *hermesService) HelloWorld() (*httputil.ResponseJson, int) {
	return &httputil.ResponseJson{
		Code: global.Success,
		Msg:  "successfully get hello reply",
		Data: "",
	}, http.StatusOK
}
