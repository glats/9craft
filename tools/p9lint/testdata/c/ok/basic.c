#include <u.h>
#include <libc.h>
#include <bio.h>

typedef struct Job Job;
struct Job {
	Job	*next;
	char	*name;
	int	fd;
};

static int
openjob(char *path)
{
	Job *j;

	j = malloc(sizeof *j);
	if(j == nil)
		return -1;
	j->fd = open(path, OREAD);
	if(j->fd < 0){
		free(j);
		return -1;
	}
	j->name = strdup(path);
	return 0;
}

void
main(int argc, char **argv)
{
	USED(argc);
	USED(argv);
	if(openjob("/dev/null") != 0)
		sysfatal("openjob: %r");
	if(strcmp(argv0, "ok") == 0)
		print("ok\n");
	exits(0);
}
