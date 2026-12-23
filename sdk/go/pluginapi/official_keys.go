package pluginapi

import _ "embed"

// OfficialKeys 写明谁能给 Vantaloom 自己的插件签名，插件市场和发布脚本都按它核对：
//
//   - roots：根公钥。每个插件仓有自己的密钥，由根密钥为一个包 ID 签发证书，新插件不用更新底座
//   - pinned：有证书之前就在用的密钥，按包 ID
//   - revoked：作废的公钥，根公钥也可以写。密钥泄露后写在这里，随底座更新生效
//
//go:embed official_keys.json
var OfficialKeys []byte
