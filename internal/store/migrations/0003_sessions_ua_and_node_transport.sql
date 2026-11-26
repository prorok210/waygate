ALTER TABLE sessions ADD COLUMN user_agent TEXT NOT NULL DEFAULT '';
ALTER TABLE nodes ADD COLUMN client_transport TEXT NOT NULL DEFAULT 'xhttp' CHECK (client_transport IN ('xhttp', 'vision'));
ALTER TABLE nodes ADD COLUMN target_exit_node_id INTEGER NULL REFERENCES nodes(id) ON DELETE SET NULL;
