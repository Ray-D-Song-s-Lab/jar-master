import com.code2roc.waragent.Application;
import java.nio.charset.StandardCharsets;
import java.util.Base64;

/** Supplies the original WAR agent argument without using the Windows code page. */
public final class JarMasterWarLauncher {
    public static void main(String[] args) {
        byte[] config = Base64.getDecoder().decode(args[0]);
        Application.main(new String[] { new String(config, StandardCharsets.UTF_8) });
    }
}
