// Package guard 是写入门口的校验：文件名、密钥、敏感串剥离。
//
// 密钥扫描是兜底而非防线——正则永远追不上厂商的新 token 格式。
// 因此这里刻意不提供 --allow-secret 之类的绕过开关：拦不住时宁可让人看见。
package guard
