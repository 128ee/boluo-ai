ALTER TABLE users ADD COLUMN wechat_openid VARCHAR(100) NULL COMMENT 'WeChat OAuth OpenID';
ALTER TABLE users ADD UNIQUE INDEX idx_users_wechat_openid (wechat_openid);
