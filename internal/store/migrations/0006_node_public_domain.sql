-- Add optional public_domain column to nodes so client subscriptions can
-- connect via a domain name instead of raw IPv4/IPv6 addresses when configured.
ALTER TABLE nodes ADD COLUMN public_domain TEXT NOT NULL DEFAULT '';
