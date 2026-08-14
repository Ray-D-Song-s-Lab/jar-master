import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;

public class Hello {
  public static void main(String[] args) throws Exception {
    int port = 8080;
    for (String arg : args) {
      if (arg.startsWith("--server.port=")) {
        port = Integer.parseInt(arg.substring("--server.port=".length()));
      }
    }
    try (ServerSocket server = new ServerSocket(port, 50, InetAddress.getByName("0.0.0.0"))) {
      while (true) {
        try (Socket socket = server.accept()) {
          byte[] body = "ok".getBytes();
          String headers =
              "HTTP/1.1 200 OK\r\n"
                  + "Content-Type: text/plain\r\n"
                  + "Content-Length: "
                  + body.length
                  + "\r\n"
                  + "Connection: close\r\n\r\n";
          OutputStream out = socket.getOutputStream();
          out.write(headers.getBytes());
          out.write(body);
        }
      }
    }
  }
}
