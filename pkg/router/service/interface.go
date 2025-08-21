package service

import (
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/httputil"
	"hermes-router/pkg/utils/zlog"
	"net/http"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

type RouterService interface {
	HelloWorld() (*httputil.ResponseJson, int)
	ChatCompletions(request *model.ChatCompletionRequest) (*httputil.ResponseJson, int)
	ChatCompletionsStream(request *model.ChatCompletionRequest, w http.ResponseWriter)
}

type hermesService struct {
	kubeConfig    *rest.Config
	dynamicClient dynamic.Interface
	clientSet     kubernetes.Interface
}

func NewRouterOperation(kubeConfig *rest.Config) (RouterService, error) {
	dynamicClient, err := dynamic.NewForConfig(kubeConfig)
	if err != nil {
		zlog.LogError("error creating dynamic client, err: %v", err)
		return nil, err
	}
	clientSet, err := kubernetes.NewForConfig(kubeConfig)
	if err != nil {
		zlog.LogError("error creating client set, err: %v", err)
		return nil, err
	}
	return &hermesService{
		kubeConfig:    kubeConfig,
		dynamicClient: dynamicClient,
		clientSet:     clientSet,
	}, nil
}
