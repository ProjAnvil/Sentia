package service

// PostingService 过账：事务内写 ledger_entries 并更新 accounts 余额；冲正走反向分录。
type PostingService struct{}
