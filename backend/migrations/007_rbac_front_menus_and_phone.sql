-- 007_rbac_front_menus_and_phone.sql
-- 为手机号登录与注册查重补充非空部分索引

CREATE INDEX IF NOT EXISTS idx_users_phone_nonempty ON users(phone) WHERE phone <> '';
