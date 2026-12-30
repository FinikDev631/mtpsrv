use std::io::{BufRead, BufReader, Read, Write};
use std::net::{TcpStream, ToSocketAddrs};
use std::time::{Duration, Instant};

pub const DEFAULT_ADDR: &str = "127.0.0.1:6399";
const IO_TIMEOUT: Duration = Duration::from_millis(250);

// The process environment wins over .env, just as apply_env does.
pub fn configured_addr(process: Option<&str>, file: Option<&str>) -> String {
    let value = process.or(file).unwrap_or("").trim();
    if value.is_empty() { DEFAULT_ADDR.to_string() } else { value.to_string() }
}

pub fn is_native_dev_service(addr: &str) -> bool {
    matches!(addr, "127.0.0.1:6399" | "localhost:6399")
}

fn response(stream: &mut TcpStream, expected: &[u8]) -> bool {
    // Limit both time and size of the reply. Never include a password in logs.
    let mut line = Vec::new();
    let mut reader = BufReader::new(stream.take(128));
    reader.read_until(b'\n', &mut line).is_ok() && line == expected
}

pub fn ping(addr: &str, password: &str) -> (bool, u128) {
    let start = Instant::now();
    let Ok(sockets) = addr.to_socket_addrs() else { return (false, 0) };
    for socket in sockets {
        let Ok(mut stream) = TcpStream::connect_timeout(&socket, IO_TIMEOUT) else { continue };
        if stream.set_read_timeout(Some(IO_TIMEOUT)).is_err()
            || stream.set_write_timeout(Some(IO_TIMEOUT)).is_err() { continue; }
        if !password.is_empty() {
            let frame = format!("*2\r\n$4\r\nAUTH\r\n${}\r\n{}\r\n", password.len(), password);
            if stream.write_all(frame.as_bytes()).is_err() || !response(&mut stream, b"+OK\r\n") { continue; }
        }
        if stream.write_all(b"*1\r\n$4\r\nPING\r\n").is_ok() && response(&mut stream, b"+PONG\r\n") {
            return (true, start.elapsed().as_millis());
        }
    }
    (false, 0)
}

pub fn unavailable_message(addr: &str) -> String {
    if is_native_dev_service(addr) {
        format!("Redis {addr} is not ready. Check the Memurai Windows service (Services / services.msc), start or restart it with administrator rights, then retry. The configured database was not changed.")
    } else if addr == "127.0.0.1:16379" || addr == "localhost:16379" {
        format!("Redis {addr} is not ready. Start the project's Docker Redis dependency (docker compose -f deploy/docker-compose.yml up -d redis), then retry.")
    } else {
        format!("Redis {addr} is not ready. Verify the configured Redis endpoint and authentication in .env or the process environment, then retry.")
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::net::TcpListener;
    use std::thread;

    #[test]
    fn exact_config_and_env_precedence() {
        assert_eq!(configured_addr(None, None), DEFAULT_ADDR);
        assert_eq!(configured_addr(None, Some("127.0.0.1:16379")), "127.0.0.1:16379");
        assert_eq!(configured_addr(Some("127.0.0.1:6379"), Some(DEFAULT_ADDR)), "127.0.0.1:6379");
        assert_eq!(configured_addr(Some(""), Some("127.0.0.1:16379")), DEFAULT_ADDR);
        assert!(is_native_dev_service(DEFAULT_ADDR));
        assert!(is_native_dev_service("localhost:6399"));
        assert!(!is_native_dev_service("127.0.0.1:16379"));
        assert!(!is_native_dev_service("192.0.2.1:6399"));
    }

    fn fake_redis(expect: Vec<u8>, reply: &'static [u8]) -> (String, thread::JoinHandle<()>) {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap().to_string();
        let handle = thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            stream.set_read_timeout(Some(Duration::from_secs(2))).unwrap();
            let mut input = vec![0; expect.len()];
            stream.read_exact(&mut input).unwrap();
            assert_eq!(input, expect);
            stream.write_all(reply).unwrap();
        });
        (addr, handle)
    }

    #[test]
    fn readiness_requires_redis_pong_not_just_tcp() {
        let (addr, h) = fake_redis(b"*1\r\n$4\r\nPING\r\n".to_vec(), b"+PONG\r\n");
        assert!(ping(&addr, "").0); h.join().unwrap();
        let (addr, h) = fake_redis(b"*1\r\n$4\r\nPING\r\n".to_vec(), b"HTTP/1.1 200 OK\r\n");
        assert!(!ping(&addr, "").0); h.join().unwrap();
    }

    #[test]
    fn readiness_accepts_authenticated_redis() {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let addr = listener.local_addr().unwrap().to_string();
        let h = thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            stream.set_read_timeout(Some(Duration::from_secs(2))).unwrap();
            let auth = b"*2\r\n$4\r\nAUTH\r\n$3\r\nabc\r\n";
            let mut input = vec![0; auth.len()];
            stream.read_exact(&mut input).unwrap();
            assert_eq!(input, auth);
            stream.write_all(b"+OK\r\n").unwrap();
            let p = b"*1\r\n$4\r\nPING\r\n";
            input.resize(p.len(), 0);
            stream.read_exact(&mut input).unwrap();
            assert_eq!(input, p);
            stream.write_all(b"+PONG\r\n").unwrap();
        });
        assert!(ping(&addr, "abc").0);
        h.join().unwrap();
    }
}

