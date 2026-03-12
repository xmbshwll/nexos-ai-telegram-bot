-- Create api_keys table
CREATE TABLE IF NOT EXISTS api_keys (
    chat_id BIGINT PRIMARY KEY,
    api_key VARCHAR(255) NOT NULL,
    model VARCHAR(255) DEFAULT 'GPT 5.1',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- Create messages table
CREATE TABLE IF NOT EXISTS messages (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    chat_id BIGINT NOT NULL,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_messages_chat_id (chat_id)
);
