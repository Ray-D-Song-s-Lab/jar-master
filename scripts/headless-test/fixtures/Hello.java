import java.io.IOException;
import java.io.InputStream;
import java.io.InterruptedIOException;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.net.SocketException;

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
          try {
            socket.setSoTimeout(5000);
            // Windows aborts the connection with an RST when a socket is closed while
            // request bytes are still unread, which surfaces on the client as
            // "An established connection was aborted by the software in your host machine".
            // Consume the request head first so the close stays graceful.
            readRequestHead(socket.getInputStream());
            byte[] body = "ok".getBytes("UTF-8");
            String headers =
                "HTTP/1.1 200 OK\r\n"
                    + "Content-Type: text/plain\r\n"
                    + "Content-Length: "
                    + body.length
                    + "\r\n"
                    + "Connection: close\r\n\r\n";
            OutputStream out = socket.getOutputStream();
            out.write(headers.getBytes("US-ASCII"));
            out.write(body);
            out.flush();
            socket.shutdownOutput();
          } catch (InterruptedIOException | SocketException ignored) {
            // The client stalled or vanished; keep serving the next connection.
          }
        }
      }
    }
  }

  private static void readRequestHead(InputStream in) throws IOException {
    int newlines = 0;
    int b;
    while ((b = in.read()) >= 0) {
      if (b == '\n') {
        if (++newlines == 2) {
          return;
        }
      } else if (b != '\r') {
        newlines = 0;
      }
    }
  }
}
