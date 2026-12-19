-- +goose Up
INSERT INTO oauth_clients(client_id,name,redirect_uris,scopes)
VALUES ('peloton-chatgpt','ChatGPT','{https://chatgpt.com/connector_platform_oauth_redirect}','{activities:read}');

-- +goose Down
DELETE FROM oauth_authorization_codes WHERE client_id='peloton-chatgpt';
DELETE FROM oauth_access_tokens WHERE client_id='peloton-chatgpt';
DELETE FROM oauth_refresh_tokens WHERE client_id='peloton-chatgpt';
DELETE FROM oauth_clients WHERE client_id='peloton-chatgpt';
