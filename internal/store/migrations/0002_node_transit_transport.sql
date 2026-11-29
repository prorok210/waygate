ALTER TABLE nodes ADD COLUMN transit_transport TEXT NOT NULL DEFAULT 'xhttp' CHECK (transit_transport IN ('xhttp', 'vision'));
