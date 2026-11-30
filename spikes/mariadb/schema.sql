CREATE TABLE users (
    id    INT AUTO_INCREMENT PRIMARY KEY,
    email VARCHAR(255) NOT NULL
);

CREATE TABLE workflows (
    id      INT AUTO_INCREMENT PRIMARY KEY,
    user_id INT NOT NULL,
    name    VARCHAR(255) NOT NULL,
    FOREIGN KEY (user_id) REFERENCES users (id)
);

CREATE TABLE nodes (
    id          INT AUTO_INCREMENT PRIMARY KEY,
    workflow_id INT NOT NULL,
    position    INT NOT NULL,
    kind        VARCHAR(16) NOT NULL,
    type        VARCHAR(255) NOT NULL,
    FOREIGN KEY (workflow_id) REFERENCES workflows (id)
);

CREATE TABLE events (
    id          INT AUTO_INCREMENT PRIMARY KEY,
    service     VARCHAR(64) NOT NULL,
    external_id VARCHAR(255) NOT NULL,
    UNIQUE (service, external_id)
);
