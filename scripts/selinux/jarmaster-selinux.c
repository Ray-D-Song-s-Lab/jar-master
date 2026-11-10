/* Host SELinux compatibility commands used when policycoreutils is absent.
 * Build against the EL7 glibc ABI, then load the host policy libraries at runtime.
 */
#include <dlfcn.h>
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>

struct selabel_handle;
typedef struct semanage_handle semanage_handle_t;
typedef struct semanage_fcontext semanage_fcontext_t;
typedef struct semanage_fcontext_key semanage_fcontext_key_t;
typedef struct semanage_context semanage_context_t;

#define API(ret, name, ...) static ret (*name)(__VA_ARGS__)
#define LOAD(lib, name) do { \
    name = (__typeof__(name))dlsym(lib, #name); \
    if (!name) { fprintf(stderr, "SELinux API %s: %s\n", #name, dlerror()); return -1; } \
} while (0)

API(int, is_selinux_enabled, void);
API(int, security_getenforce, void);
API(struct selabel_handle *, selabel_open, unsigned int, const void *, unsigned int);
API(int, selabel_lookup_raw, struct selabel_handle *, char **, const char *, int);
API(void, selabel_close, struct selabel_handle *);
API(int, lgetfilecon_raw, const char *, char **);
API(void, freecon, char *);
API(int, selinux_restorecon, const char *, unsigned int);

API(semanage_handle_t *, semanage_handle_create, void);
API(void, semanage_handle_destroy, semanage_handle_t *);
API(int, semanage_connect, semanage_handle_t *);
API(int, semanage_disconnect, semanage_handle_t *);
API(int, semanage_begin_transaction, semanage_handle_t *);
API(int, semanage_commit, semanage_handle_t *);
API(int, semanage_mls_enabled, semanage_handle_t *);
API(int, semanage_fcontext_list_local, semanage_handle_t *, semanage_fcontext_t ***, unsigned int *);
API(const char *, semanage_fcontext_get_expr, const semanage_fcontext_t *);
API(semanage_context_t *, semanage_fcontext_get_con, const semanage_fcontext_t *);
API(void, semanage_fcontext_free, semanage_fcontext_t *);
API(int, semanage_fcontext_key_create, semanage_handle_t *, const char *, int, semanage_fcontext_key_t **);
API(void, semanage_fcontext_key_free, semanage_fcontext_key_t *);
API(int, semanage_fcontext_query_local, semanage_handle_t *, const semanage_fcontext_key_t *, semanage_fcontext_t **);
API(int, semanage_fcontext_exists_local, semanage_handle_t *, const semanage_fcontext_key_t *, int *);
API(int, semanage_fcontext_create, semanage_handle_t *, semanage_fcontext_t **);
API(int, semanage_fcontext_set_expr, semanage_handle_t *, semanage_fcontext_t *, const char *);
API(int, semanage_fcontext_set_con, semanage_handle_t *, semanage_fcontext_t *, semanage_context_t *);
API(int, semanage_fcontext_modify_local, semanage_handle_t *, const semanage_fcontext_key_t *, const semanage_fcontext_t *);
API(int, semanage_fcontext_del_local, semanage_handle_t *, const semanage_fcontext_key_t *);
API(int, semanage_context_to_string, semanage_handle_t *, const semanage_context_t *, char **);
API(int, semanage_context_from_string, semanage_handle_t *, const char *, semanage_context_t **);
API(const char *, semanage_context_get_type, const semanage_context_t *);
API(void, semanage_context_free, semanage_context_t *);

static int load_selinux(void) {
    void *lib = dlopen("libselinux.so.1", RTLD_NOW | RTLD_LOCAL);
    if (!lib) { fprintf(stderr, "%s\n", dlerror()); return -1; }
    LOAD(lib, is_selinux_enabled);
    LOAD(lib, security_getenforce);
    LOAD(lib, selabel_open);
    LOAD(lib, selabel_lookup_raw);
    LOAD(lib, selabel_close);
    LOAD(lib, lgetfilecon_raw);
    LOAD(lib, freecon);
    LOAD(lib, selinux_restorecon);
    return 0;
}

static int load_semanage(void) {
    void *lib = dlopen("libsemanage.so.2", RTLD_NOW | RTLD_LOCAL);
    if (!lib) lib = dlopen("libsemanage.so.1", RTLD_NOW | RTLD_LOCAL);
    if (!lib) { fprintf(stderr, "%s\n", dlerror()); return -1; }
    LOAD(lib, semanage_handle_create);
    LOAD(lib, semanage_handle_destroy);
    LOAD(lib, semanage_connect);
    LOAD(lib, semanage_disconnect);
    LOAD(lib, semanage_begin_transaction);
    LOAD(lib, semanage_commit);
    LOAD(lib, semanage_mls_enabled);
    LOAD(lib, semanage_fcontext_list_local);
    LOAD(lib, semanage_fcontext_get_expr);
    LOAD(lib, semanage_fcontext_get_con);
    LOAD(lib, semanage_fcontext_free);
    LOAD(lib, semanage_fcontext_key_create);
    LOAD(lib, semanage_fcontext_key_free);
    LOAD(lib, semanage_fcontext_query_local);
    LOAD(lib, semanage_fcontext_exists_local);
    LOAD(lib, semanage_fcontext_create);
    LOAD(lib, semanage_fcontext_set_expr);
    LOAD(lib, semanage_fcontext_set_con);
    LOAD(lib, semanage_fcontext_modify_local);
    LOAD(lib, semanage_fcontext_del_local);
    LOAD(lib, semanage_context_to_string);
    LOAD(lib, semanage_context_from_string);
    LOAD(lib, semanage_context_get_type);
    LOAD(lib, semanage_context_free);
    return 0;
}

static int list_rules(semanage_handle_t *handle) {
    semanage_fcontext_t **records = NULL;
    unsigned int count = 0;
    if (semanage_fcontext_list_local(handle, &records, &count) < 0) return -1;
    int result = 0;
    for (unsigned int i = 0; i < count; i++) {
        const semanage_context_t *context = semanage_fcontext_get_con(records[i]);
        char *text = NULL;
        if (!context) {
            printf("%s all files <<none>>\n", semanage_fcontext_get_expr(records[i]));
        } else if (semanage_context_to_string(handle, context, &text) < 0) {
            result = -1;
        } else {
            printf("%s all files %s\n", semanage_fcontext_get_expr(records[i]), text);
        }
        free(text);
        semanage_fcontext_free(records[i]);
    }
    free(records);
    return result;
}

static int change_rule(semanage_handle_t *handle, const char *pattern, const char *type) {
    enum { FCONTEXT_ALL = 0 };
    semanage_fcontext_key_t *key = NULL;
    semanage_fcontext_t *record = NULL;
    semanage_context_t *context = NULL;
    int result = -1, exists = 0;
    char *label = NULL;
    if (semanage_begin_transaction(handle) < 0 ||
        semanage_fcontext_key_create(handle, pattern, FCONTEXT_ALL, &key) < 0) goto done;
    if (!type) {
        if (semanage_fcontext_del_local(handle, key) == 0) result = semanage_commit(handle);
        goto done;
    }
    if (semanage_fcontext_exists_local(handle, key, &exists) < 0) goto done;
    if (exists) {
        if (semanage_fcontext_query_local(handle, key, &record) < 0) goto done;
        const semanage_context_t *current = semanage_fcontext_get_con(record);
        if (current && strcmp(semanage_context_get_type(current), type) == 0) result = 0;
        else fprintf(stderr, "Conflicting SELinux rule: %s\n", pattern);
        goto done;
    }
    int mls = semanage_mls_enabled(handle);
    if (mls < 0 || asprintf(&label, "system_u:object_r:%s%s", type, mls ? ":s0" : "") < 0) goto done;
    if (semanage_context_from_string(handle, label, &context) < 0 ||
        semanage_fcontext_create(handle, &record) < 0 ||
        semanage_fcontext_set_expr(handle, record, pattern) < 0 ||
        semanage_fcontext_set_con(handle, record, context) < 0 ||
        semanage_fcontext_modify_local(handle, key, record) < 0) goto done;
    result = semanage_commit(handle);
done:
    free(label);
    if (context) semanage_context_free(context);
    if (record) semanage_fcontext_free(record);
    if (key) semanage_fcontext_key_free(key);
    return result;
}

static int fcontext(int argc, char **argv) {
    if (load_semanage() < 0) return -1;
    semanage_handle_t *handle = semanage_handle_create();
    if (!handle) return -1;
    int result = -1;
    if (semanage_connect(handle) == 0) {
        if (argc == 4 && !strcmp(argv[2], "-l") && !strcmp(argv[3], "-C")) result = list_rules(handle);
        else if (argc == 6 && !strcmp(argv[2], "-a") && !strcmp(argv[3], "-t")) result = change_rule(handle, argv[5], argv[4]);
        else if (argc == 4 && !strcmp(argv[2], "-d")) result = change_rule(handle, argv[3], NULL);
        else fprintf(stderr, "Unsupported semanage fcontext arguments\n");
        semanage_disconnect(handle);
    }
    semanage_handle_destroy(handle);
    return result;
}

static int match_context(const char *path, int verify) {
    struct stat info;
    int mode = 0;
    if (lstat(path, &info) == 0) mode = info.st_mode;
    else if (verify || errno != ENOENT) { perror(path); return -1; }
    struct selabel_handle *handle = selabel_open(0, NULL, 0); /* SELABEL_CTX_FILE */
    if (!handle) { perror("selabel_open"); return -1; }
    char *expected = NULL, *actual = NULL;
    int result = selabel_lookup_raw(handle, &expected, path, mode);
    if (result < 0) perror(path);
    else if (!verify) puts(expected);
    else if (lgetfilecon_raw(path, &actual) < 0) { perror(path); result = -1; }
    else if (strcmp(expected, actual)) {
        fprintf(stderr, "%s has context %s, expected %s\n", path, actual, expected);
        result = -1;
    }
    if (actual) freecon(actual);
    if (expected) freecon(expected);
    selabel_close(handle);
    return result;
}

int main(int argc, char **argv) {
    const char *command = strrchr(argv[0], '/');
    command = command ? command + 1 : argv[0];
    if (argc == 2 && !strcmp(argv[1], "--probe")) {
        return (!strcmp(command, "semanage") ? load_semanage() : load_selinux()) < 0;
    }
    if (!strcmp(command, "semanage") && argc >= 2 && !strcmp(argv[1], "fcontext")) {
        if (fcontext(argc, argv) >= 0) return 0;
        fprintf(stderr, "SELinux fcontext operation failed\n");
        return 1;
    }
    if (load_selinux() < 0) return 1;
    if (!strcmp(command, "getenforce") && argc == 1) {
        int enabled = is_selinux_enabled();
        if (enabled == 0) { puts("Disabled"); return 0; }
        int mode = enabled < 0 ? -1 : security_getenforce();
        if (mode < 0) { perror("security_getenforce"); return 1; }
        puts(mode ? "Enforcing" : "Permissive");
        return 0;
    }
    if (!strcmp(command, "matchpathcon") && argc == 3 && (!strcmp(argv[1], "-n") || !strcmp(argv[1], "-V"))) {
        return match_context(argv[2], !strcmp(argv[1], "-V")) < 0;
    }
    if (!strcmp(command, "restorecon") && argc == 3 && (!strcmp(argv[1], "-F") || !strcmp(argv[1], "-RF"))) {
        enum { SET_SPECFILE_CTX = 4, RECURSE = 8, REALPATH = 64 };
        unsigned int flags = SET_SPECFILE_CTX | REALPATH;
        if (!strcmp(argv[1], "-RF")) flags |= RECURSE;
        if (selinux_restorecon(argv[2], flags) == 0) return 0;
        perror(argv[2]);
        return 1;
    }
    fprintf(stderr, "Unsupported SELinux command: %s\n", command);
    return 1;
}
