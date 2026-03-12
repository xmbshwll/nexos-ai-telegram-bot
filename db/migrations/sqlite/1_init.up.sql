-- Create api_keys table
CREATE TABLE IF NOT EXISTS api_keys (
    chat_id INTEGER PRIMARY KEY,
    api_key TEXT NOT NULL,
    model TEXT DEFAULT 'GPT 5.1',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Create messages table
CREATE TABLE IF NOT EXISTS messages (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id INTEGER NOT NULL,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Create index on chat_id for messages
CREATE INDEX IF NOT EXISTS idx_messages_chat_id ON messages(chat_id);
