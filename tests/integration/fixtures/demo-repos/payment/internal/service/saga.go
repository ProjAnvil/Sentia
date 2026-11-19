package service

// SagaEngine durable 支付工作流：bank.commands 前向，失败走 core 冲正补偿。
type SagaEngine struct{}
