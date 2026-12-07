// Package adminclient 封装 XXL-JOB 3.1.1 Admin 管理接口中的 Job 和 JobLog 操作。
//
// 包不直接访问数据库，不管理执行器分组、用户、Dashboard 或 GLUE 编辑器。
// 认证使用专用服务账号登录并获得 XXL_JOB_LOGIN_IDENTITY Cookie。
package adminclient
