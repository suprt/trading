package application

type Service struct {
	*CreateOrderUseCase
	*GetOrderUseCase
	*CancelOrderUseCase
	*ListOrdersUseCase
}

func NewService(
	createOrder *CreateOrderUseCase,
	getOrder *GetOrderUseCase,
	cancelOrder *CancelOrderUseCase,
	listOrders *ListOrdersUseCase,
) *Service {
	return &Service{
		CreateOrderUseCase: createOrder,
		GetOrderUseCase:    getOrder,
		CancelOrderUseCase: cancelOrder,
		ListOrdersUseCase:  listOrders,
	}
}
